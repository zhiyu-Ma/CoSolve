-- 项目协同 | SQLite 数据模型 V0.2 | 供空库初始化及评审，已有数据库请另行迁移
-- 每个连接都开启外键。时间为 UTC Unix 秒，业务枚举在设计稿中说明。
-- 所有 id 由服务分配或取自 SQLite。project_id 与对象 id 一起用于隔离项目。
PRAGMA foreign_keys = ON;
BEGIN;

-- 1. 项目、参与者和问题结构
CREATE TABLE project (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  feedback_seconds INTEGER NOT NULL CHECK (feedback_seconds > 0),
  creator_id INTEGER NOT NULL,
  FOREIGN KEY (id, creator_id) REFERENCES participant(project_id, human_id)
    DEFERRABLE INITIALLY DEFERRED
);

CREATE TABLE participant (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES project(id),
  kind TEXT NOT NULL CHECK (kind IN ('human','agent')),
  human_id INTEGER GENERATED ALWAYS AS
    (CASE WHEN kind = 'human' THEN id END) VIRTUAL, -- 人员专用外键，沿用同一参与者编号
  ref TEXT NOT NULL,                 -- 账号标识或 Agent 配置标识，不放凭证
  name TEXT NOT NULL,
  settings TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(settings)),
  enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0,1)),
  is_default INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0,1)),
  CHECK (is_default = 0 OR (kind = 'agent' AND enabled = 1)),
  UNIQUE (project_id, id),
  UNIQUE (project_id, human_id),
  UNIQUE (project_id, kind, ref)
);
CREATE UNIQUE INDEX one_default_agent ON participant(project_id) WHERE is_default = 1;

-- 创建项目及其创建人需在同一事务。创建人默认拥有全部管理权限。
-- 此表只存授予其他人的具体管理操作，变更历史见 activity。
CREATE TABLE project_permission (
  project_id INTEGER NOT NULL REFERENCES project(id),
  person_id INTEGER NOT NULL,
  action TEXT NOT NULL CHECK (action IN
    ('manage_members','manage_agents','manage_goals','manage_settings','grant_resources')),
  granted_at INTEGER NOT NULL,
  PRIMARY KEY (project_id, person_id, action),
  FOREIGN KEY (project_id, person_id) REFERENCES participant(project_id, human_id)
);

-- 建问题和定义第 1 版要放在同一事务。当前定义外键到提交时检查。
CREATE TABLE issue (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES project(id),
  parent_id INTEGER,
  decision_person_id INTEGER,        -- 只有根问题有，和负责人分开
  owner_id INTEGER,                  -- 分配给人但尚未接受时可空
  owner_epoch INTEGER NOT NULL DEFAULT 0 CHECK (owner_epoch >= 0),
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
  definition_rev INTEGER NOT NULL DEFAULT 1 CHECK (definition_rev >= 1),
  resolved_rev INTEGER,
  state TEXT NOT NULL DEFAULT 'active'
    CHECK (state IN ('active','resolved','paused','terminated')),
  next_feedback_at INTEGER,
  created_at INTEGER NOT NULL,
  UNIQUE (project_id, id),
  CHECK ((parent_id IS NULL) = (decision_person_id IS NOT NULL)),
  CHECK (parent_id IS NULL OR parent_id <> id),
  CHECK ((state = 'resolved') = (resolved_rev IS NOT NULL)),
  CHECK (resolved_rev IS NULL OR resolved_rev BETWEEN 1 AND definition_rev),
  FOREIGN KEY (project_id, parent_id) REFERENCES issue(project_id, id),
  FOREIGN KEY (project_id, decision_person_id) REFERENCES participant(project_id, human_id),
  FOREIGN KEY (project_id, owner_id) REFERENCES participant(project_id, id),
  FOREIGN KEY (project_id, id, definition_rev)
    REFERENCES issue_revision(project_id, issue_id, rev) DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (project_id, id, resolved_rev)
    REFERENCES issue_revision(project_id, issue_id, rev)
);
CREATE INDEX issue_children ON issue(project_id, parent_id);
CREATE INDEX issue_owner ON issue(project_id, owner_id);
CREATE INDEX feedback_due ON issue(next_feedback_at)
  WHERE state = 'active' AND owner_id IS NOT NULL;

-- 新节点只挂到已经存在的父节点。首版不允许事后改挂或迁项目。
CREATE TRIGGER existing_parent BEFORE INSERT ON issue
WHEN NEW.parent_id IS NOT NULL AND NOT EXISTS (
  SELECT 1 FROM issue WHERE project_id = NEW.project_id AND id = NEW.parent_id
)
BEGIN SELECT RAISE(ABORT, 'parent must already exist in this project'); END;
CREATE TRIGGER fixed_tree BEFORE UPDATE OF id, project_id, parent_id ON issue
WHEN NEW.id <> OLD.id OR NEW.project_id <> OLD.project_id OR NEW.parent_id IS NOT OLD.parent_id
BEGIN SELECT RAISE(ABORT, 'issue identity and parent are fixed'); END;

CREATE TABLE issue_revision (
  project_id INTEGER NOT NULL,
  issue_id INTEGER NOT NULL,
  rev INTEGER NOT NULL CHECK (rev >= 1),
  title TEXT NOT NULL,
  scope TEXT NOT NULL,
  criteria TEXT NOT NULL,
  author_id INTEGER NOT NULL,
  reason TEXT NOT NULL CHECK (length(trim(reason)) > 0),
  created_at INTEGER NOT NULL,
  PRIMARY KEY (project_id, issue_id, rev),
  FOREIGN KEY (project_id, issue_id) REFERENCES issue(project_id, id),
  FOREIGN KEY (project_id, author_id) REFERENCES participant(project_id, id)
);

CREATE TABLE dependency (
  project_id INTEGER NOT NULL,
  consumer_id INTEGER NOT NULL,
  provider_id INTEGER NOT NULL,
  reason TEXT NOT NULL CHECK (length(trim(reason)) > 0),
  PRIMARY KEY (project_id, consumer_id, provider_id),
  CHECK (consumer_id <> provider_id),
  FOREIGN KEY (project_id, consumer_id) REFERENCES issue(project_id, id),
  FOREIGN KEY (project_id, provider_id) REFERENCES issue(project_id, id)
);
CREATE INDEX dependency_reverse ON dependency(project_id, provider_id);

-- 只沿管理树向上查找，横向依赖不在此视图内。depth=1 为直接上层。
CREATE VIEW issue_ancestor AS
WITH RECURSIVE path(project_id,issue_id,ancestor_id,depth) AS (
  SELECT project_id,id,parent_id,1 FROM issue WHERE parent_id IS NOT NULL
  UNION ALL
  SELECT p.project_id,p.issue_id,i.parent_id,p.depth+1
  FROM path p JOIN issue i ON i.project_id=p.project_id AND i.id=p.ancestor_id
  WHERE i.parent_id IS NOT NULL
)
SELECT * FROM path;

-- 2. 运行、操作、待回复请求和认知
CREATE TABLE run (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL,
  issue_id INTEGER NOT NULL,
  agent_id INTEGER NOT NULL,
  owner_epoch INTEGER NOT NULL,
  phase TEXT NOT NULL CHECK (phase IN ('starting','running','stopping','unknown','exited','failed')),
  config_snapshot TEXT NOT NULL CHECK (json_valid(config_snapshot)),
  runtime_ref TEXT,                  -- 本次实例标识
  session_ref TEXT,                  -- 可选会话引用。允许新运行恢复旧会话
  can_push INTEGER NOT NULL DEFAULT 0 CHECK (can_push IN (0,1)),
  reminder_id INTEGER,
  started_at INTEGER NOT NULL,
  ended_at INTEGER,
  exit_reason TEXT,
  CHECK ((phase IN ('exited','failed')) = (ended_at IS NOT NULL)),
  CHECK (ended_at IS NULL OR ended_at >= started_at),
  UNIQUE (project_id, issue_id, agent_id, id),
  FOREIGN KEY (project_id, issue_id) REFERENCES issue(project_id, id),
  FOREIGN KEY (project_id, agent_id) REFERENCES participant(project_id, id),
  FOREIGN KEY (project_id, issue_id, reminder_id) REFERENCES request(project_id, issue_id, id)
);
CREATE UNIQUE INDEX one_open_run ON run(issue_id) WHERE ended_at IS NULL;
CREATE UNIQUE INDEX one_supplement_run ON run(reminder_id) WHERE reminder_id IS NOT NULL;

-- 分配与实例启动分开。身份在启动时与当前问题绑定，后续工具调用仍需逐次校验。
CREATE TRIGGER run_binding BEFORE INSERT ON run
WHEN NOT EXISTS (
  SELECT 1 FROM issue i JOIN participant p
    ON p.project_id=i.project_id AND p.id=i.owner_id
  WHERE i.project_id=NEW.project_id AND i.id=NEW.issue_id
    AND i.owner_id=NEW.agent_id AND i.owner_epoch=NEW.owner_epoch
    AND p.kind='agent' AND p.enabled=1 AND i.state IN ('active','resolved')
    AND (NEW.reminder_id IS NULL OR EXISTS (
      SELECT 1 FROM request m WHERE m.id=NEW.reminder_id AND m.issue_id=i.id
        AND m.project_id=i.project_id AND m.kind='reminder' AND m.stage IN ('open','processing')
    ))
)
BEGIN SELECT RAISE(ABORT,'invalid run binding or issue state'); END;
CREATE TRIGGER fixed_run_binding BEFORE UPDATE OF id,project_id,issue_id,agent_id,owner_epoch ON run
WHEN NEW.id<>OLD.id OR NEW.project_id<>OLD.project_id OR NEW.issue_id<>OLD.issue_id
  OR NEW.agent_id<>OLD.agent_id OR NEW.owner_epoch<>OLD.owner_epoch
BEGIN SELECT RAISE(ABORT,'run binding cannot change'); END;
CREATE TRIGGER safe_handoff BEFORE UPDATE OF owner_id,owner_epoch ON issue
WHEN (NEW.owner_id IS NOT OLD.owner_id OR NEW.owner_epoch<>OLD.owner_epoch)
 AND (NEW.owner_epoch<>OLD.owner_epoch+1 OR NEW.version<=OLD.version
   OR EXISTS (SELECT 1 FROM run WHERE issue_id=OLD.id AND ended_at IS NULL))
BEGIN SELECT RAISE(ABORT,'finish the previous run and advance the ownership epoch'); END;

-- 一次显式操作一条记录，同时作为对外事件。origin_issue_id 是行动来源，issue_id 是受影响问题。
-- send_feedback 直接指向接收问题，不要求存在 dependency。report_progress 用于报告自身进展。
CREATE TABLE activity (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES project(id),
  issue_id INTEGER,
  origin_issue_id INTEGER,
  actor_id INTEGER,                  -- 系统事件可空
  run_id INTEGER,
  kind TEXT NOT NULL,
  reply_to_id INTEGER,               -- 可选关联原始事件，非送达回执
  command_id TEXT NOT NULL,          -- 调用方的稳定重试编号
  input_ref TEXT NOT NULL,           -- 规范化后的原请求或其不可变引用
  reason TEXT,
  result TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(result)),
  created_at INTEGER NOT NULL,
  CHECK (run_id IS NULL OR (origin_issue_id IS NOT NULL AND actor_id IS NOT NULL)),
  CHECK (kind NOT IN ('resolve','reopen','pause','resume','terminate','redefine',
                      'confirm_resolution','adopt','decline_result','request_grant','decline_grant')
         OR (reason IS NOT NULL AND length(trim(reason)) > 0)),
  UNIQUE (project_id, id),
  FOREIGN KEY (project_id, issue_id) REFERENCES issue(project_id, id),
  CHECK (kind <> 'send_feedback' OR (issue_id IS NOT NULL AND actor_id IS NOT NULL)),
  CHECK (kind <> 'report_progress' OR (issue_id IS NOT NULL AND actor_id IS NOT NULL
                                      AND origin_issue_id IS issue_id)),
  FOREIGN KEY (project_id, reply_to_id) REFERENCES activity(project_id, id),
  FOREIGN KEY (project_id, origin_issue_id) REFERENCES issue(project_id, id),
  FOREIGN KEY (project_id, actor_id) REFERENCES participant(project_id, id),
  FOREIGN KEY (project_id, origin_issue_id, actor_id, run_id)
    REFERENCES run(project_id, issue_id, agent_id, id)
);
CREATE UNIQUE INDEX command_once ON activity(
  project_id, ifnull('actor/' || actor_id, 'system'), ifnull('run/' || run_id, 'no-run'), command_id
);
CREATE INDEX activity_timeline ON activity(project_id, issue_id, id);
CREATE INDEX activity_report ON activity(run_id, kind);

-- 邀请定向到人。随问题交接的请求定向到问题，读取时再找当前负责人。
CREATE TABLE request (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL,
  issue_id INTEGER NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('invite','adoption','grant','reminder','escalation','evaluation')),
  to_person_id INTEGER,
  to_issue_id INTEGER,
  source_event_id INTEGER NOT NULL,
  environment_id INTEGER,            -- 以下五列仅用于资源申请，用途见发起事件 reason
  operation TEXT,
  resource TEXT,
  requested_until INTEGER,
  source_grant_id INTEGER,           -- 路由到上层时指向拟使用的授权，交人初授时留空
  details TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(details)),
  due_at INTEGER,
  stage TEXT NOT NULL DEFAULT 'open' CHECK (stage IN ('open','processing','closed','cancelled')),
  close_event_id INTEGER,
  CHECK ((to_person_id IS NULL) <> (to_issue_id IS NULL)),
  CHECK (kind <> 'invite' OR to_person_id IS NOT NULL),
  CHECK ((kind='grant' AND environment_id IS NOT NULL AND operation IS NOT NULL
           AND resource IS NOT NULL AND (source_grant_id IS NOT NULL)=(to_issue_id IS NOT NULL))
      OR (kind<>'grant' AND environment_id IS NULL AND operation IS NULL AND resource IS NULL
           AND requested_until IS NULL AND source_grant_id IS NULL)),
  FOREIGN KEY (project_id,environment_id) REFERENCES environment(project_id,id),
  FOREIGN KEY (project_id,to_issue_id,source_grant_id)
    REFERENCES access_grant(project_id,issue_id,id),
  CHECK ((stage IN ('closed','cancelled')) = (close_event_id IS NOT NULL)),
  UNIQUE (project_id, issue_id, id),
  FOREIGN KEY (project_id, issue_id) REFERENCES issue(project_id, id),
  FOREIGN KEY (project_id, to_person_id) REFERENCES participant(project_id, human_id),
  FOREIGN KEY (project_id, to_issue_id) REFERENCES issue(project_id, id),
  FOREIGN KEY (project_id, source_event_id) REFERENCES activity(project_id, id),
  FOREIGN KEY (project_id, close_event_id) REFERENCES activity(project_id, id)
);
CREATE UNIQUE INDEX one_pending_invite ON request(issue_id)
  WHERE kind = 'invite' AND stage IN ('open','processing');
CREATE UNIQUE INDEX one_feedback_round ON request(issue_id)
  WHERE kind = 'reminder' AND stage IN ('open','processing');
CREATE INDEX request_person ON request(project_id, to_person_id, stage);
CREATE INDEX request_issue ON request(project_id, to_issue_id, stage);

-- 授权申请的发起事件承载用途，申请不能复用其他问题的理由。
CREATE TRIGGER grant_request_source BEFORE INSERT ON request
WHEN NEW.kind='grant' AND NOT EXISTS (
  SELECT 1 FROM activity a WHERE a.project_id=NEW.project_id AND a.id=NEW.source_event_id
    AND a.issue_id=NEW.issue_id AND a.kind='request_grant'
)
BEGIN SELECT RAISE(ABORT,'resource request requires its own reason'); END;

-- 终态请求不能原地改派或重开。补充依据后重新申请要使用新编号。
CREATE TRIGGER closed_request BEFORE UPDATE ON request
WHEN OLD.stage IN ('closed','cancelled')
BEGIN SELECT RAISE(ABORT,'request already finished'); END;
CREATE TRIGGER grant_outcome BEFORE UPDATE OF stage ON request
WHEN OLD.kind='grant' AND NEW.stage='closed' AND NOT EXISTS (
  SELECT 1 FROM activity a
  WHERE a.project_id=OLD.project_id AND a.id=NEW.close_event_id
    AND a.issue_id=OLD.issue_id AND a.kind IN ('approve_grant','decline_grant')
    AND ((OLD.to_person_id IS NOT NULL AND a.actor_id=OLD.to_person_id) OR
         (OLD.to_issue_id IS NOT NULL AND a.origin_issue_id=OLD.to_issue_id AND EXISTS (
            SELECT 1 FROM issue i WHERE i.id=OLD.to_issue_id AND i.owner_id=a.actor_id)))
    AND ((a.kind='approve_grant' AND EXISTS (
           SELECT 1 FROM access_grant g WHERE g.request_id=OLD.id AND g.approved_by=a.actor_id))
      OR (a.kind='decline_grant' AND NOT EXISTS (
           SELECT 1 FROM access_grant g WHERE g.request_id=OLD.id)))
)
BEGIN SELECT RAISE(ABORT,'grant outcome does not match decision'); END;

-- 同一问题内按 note_key 区分文档。每次修改都插入一个新版本。
CREATE TABLE note (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL,
  issue_id INTEGER NOT NULL,
  note_key TEXT NOT NULL,
  rev INTEGER NOT NULL CHECK (rev > 0),
  kind TEXT NOT NULL CHECK (kind IN ('overview','detail','artifact')),
  body TEXT NOT NULL,
  evidence_ref TEXT,                 -- 文件版本、报告地址或完整 Git 提交号
  context TEXT NOT NULL DEFAULT '',  -- 适用环境、条件
  event_id INTEGER NOT NULL,
  CHECK ((kind = 'overview') = (note_key = 'overview')),
  CHECK (kind <> 'artifact' OR (evidence_ref IS NOT NULL AND length(trim(evidence_ref)) > 0)),
  UNIQUE (project_id, id),
  UNIQUE (project_id, issue_id, note_key, rev),
  UNIQUE (project_id,event_id),
  FOREIGN KEY (project_id, issue_id) REFERENCES issue(project_id, id),
  FOREIGN KEY (project_id, event_id) REFERENCES activity(project_id, id)
);

-- 仅当前负责人可以追加版本。Agent 必须从当前问题的有效实例提交。
CREATE TRIGGER note_author BEFORE INSERT ON note
WHEN NOT EXISTS (
  SELECT 1 FROM issue i
  JOIN participant p ON p.project_id=i.project_id AND p.id=i.owner_id
  JOIN activity a ON a.project_id=i.project_id AND a.issue_id=i.id AND a.actor_id=i.owner_id
  WHERE i.project_id=NEW.project_id AND i.id=NEW.issue_id AND a.id=NEW.event_id
    AND p.enabled=1 AND a.kind='save_note' AND a.origin_issue_id=i.id
    AND ((p.kind='human' AND a.run_id IS NULL) OR EXISTS (
         SELECT 1 FROM run r WHERE r.id=a.run_id AND r.issue_id=i.id
           AND r.owner_epoch=i.owner_epoch AND r.phase='running' AND r.ended_at IS NULL))
)
BEGIN SELECT RAISE(ABORT,'only the current owner may write this note'); END;
CREATE TRIGGER note_no_update BEFORE UPDATE ON note
BEGIN SELECT RAISE(ABORT,'append a new revision instead'); END;
CREATE TRIGGER note_no_delete BEFORE DELETE ON note
BEGIN SELECT RAISE(ABORT,'retain note history'); END;

-- 3. 订阅与投递。接收方即依赖方。取消依赖时只删除附属订阅，历史活动和投递保留。
CREATE TABLE subscription (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL,
  receiver_id INTEGER NOT NULL,
  source_kind TEXT NOT NULL DEFAULT 'issue' CHECK (source_kind IN ('issue','timer','external')),
  source_id INTEGER,                  -- 提供方问题
  external_ref TEXT,                  -- 实验、告警等外部事件源
  event_kind TEXT NOT NULL,
  mode TEXT NOT NULL CHECK (mode IN ('record','notify','wake')),
  once_only INTEGER NOT NULL DEFAULT 1 CHECK (once_only IN (0,1)),
  next_at INTEGER,
  period_seconds INTEGER CHECK (period_seconds > 0),
  disabled_at INTEGER,
  CHECK (
    (source_kind='issue' AND source_id IS NOT NULL AND external_ref IS NULL
       AND next_at IS NULL AND period_seconds IS NULL)
    OR (source_kind='timer' AND source_id IS NULL AND external_ref IS NULL
       AND (next_at IS NOT NULL OR disabled_at IS NOT NULL)
       AND ((once_only=1)=(period_seconds IS NULL)))
    OR (source_kind='external' AND source_id IS NULL AND external_ref IS NOT NULL
       AND length(trim(external_ref))>0 AND next_at IS NULL AND period_seconds IS NULL)
  ),
  FOREIGN KEY (project_id, receiver_id) REFERENCES issue(project_id, id),
  FOREIGN KEY (project_id, receiver_id, source_id)
    REFERENCES dependency(project_id,consumer_id,provider_id) ON DELETE CASCADE
);
CREATE INDEX subscription_source ON subscription(project_id, source_id, event_kind)
  WHERE disabled_at IS NULL;
CREATE INDEX subscription_time ON subscription(next_at) WHERE disabled_at IS NULL;
CREATE INDEX subscription_external ON subscription(project_id,external_ref,event_kind)
  WHERE disabled_at IS NULL AND source_kind='external';

CREATE TABLE delivery (
  project_id INTEGER NOT NULL,
  event_id INTEGER NOT NULL,
  receiver_id INTEGER NOT NULL,       -- 接收问题
  mode TEXT NOT NULL CHECK (mode IN ('record','notify','wake')),
  retry_at INTEGER,                  -- 空值表示不立即重试，可留待下次读取
  delivered_at INTEGER,
  handled_at INTEGER,                -- 接收方显式处理，和已送达分开
  CHECK (handled_at IS NULL OR (delivered_at IS NOT NULL AND handled_at >= delivered_at)),
  PRIMARY KEY (project_id, event_id, receiver_id),
  FOREIGN KEY (project_id, event_id) REFERENCES activity(project_id, id),
  FOREIGN KEY (project_id, receiver_id) REFERENCES issue(project_id, id)
);
CREATE INDEX pending_delivery ON delivery(retry_at)
  WHERE delivered_at IS NULL AND retry_at IS NOT NULL;

-- 4. 执行环境、授权、真实写入
CREATE TABLE environment (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES project(id),
  issue_id INTEGER,                  -- 空值表示项目公共环境
  location TEXT NOT NULL,
  retired_at INTEGER,
  UNIQUE (project_id, id),
  FOREIGN KEY (project_id, issue_id) REFERENCES issue(project_id, id)
);
CREATE UNIQUE INDEX live_environment ON environment(project_id, location) WHERE retired_at IS NULL;

-- 一行对应一个明确的环境、资源和操作。多项权限分行授予。
CREATE TABLE access_grant (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL,
  issue_id INTEGER NOT NULL,          -- 被授权问题
  environment_id INTEGER NOT NULL,
  operation TEXT NOT NULL CHECK (length(trim(operation))>0),
  resource TEXT NOT NULL CHECK (length(trim(resource))>0),
  approved_by INTEGER NOT NULL,       -- 初授为有权的人，下放为来源问题的当前负责人
  granted_at INTEGER NOT NULL,
  expires_at INTEGER,
  revoked_at INTEGER,
  source_grant_id INTEGER,            -- 直接来源。NULL 表示由人初授
  can_delegate INTEGER NOT NULL DEFAULT 0 CHECK (can_delegate IN (0,1)),
  request_id INTEGER UNIQUE,          -- 主动授予时可空
  CHECK (expires_at IS NULL OR expires_at > granted_at),
  CHECK (revoked_at IS NULL OR revoked_at >= granted_at),
  CHECK (source_grant_id IS NULL OR source_grant_id<>id),
  UNIQUE (project_id,id),
  UNIQUE (project_id,issue_id,id),
  FOREIGN KEY (project_id, issue_id) REFERENCES issue(project_id, id),
  FOREIGN KEY (project_id, environment_id) REFERENCES environment(project_id, id),
  FOREIGN KEY (project_id, approved_by) REFERENCES participant(project_id, id),
  FOREIGN KEY (project_id, source_grant_id) REFERENCES access_grant(project_id,id),
  FOREIGN KEY (project_id, issue_id, request_id) REFERENCES request(project_id,issue_id,id)
);
CREATE INDEX grant_origin ON access_grant(project_id,source_grant_id);
CREATE INDEX grant_subject ON access_grant(project_id,issue_id,environment_id,operation,resource);

-- 从当前有效的初授开始，沿授权来源向下展开。已有授权不依赖上级问题的状态和现任负责人。
CREATE VIEW effective_grant AS
WITH RECURSIVE
  live AS (
    SELECT g.* FROM access_grant g JOIN environment e
      ON e.project_id=g.project_id AND e.id=g.environment_id
    WHERE e.retired_at IS NULL AND g.revoked_at IS NULL AND g.granted_at<=unixepoch()
      AND (g.expires_at IS NULL OR g.expires_at>unixepoch())
  ),
  chain AS (
    SELECT * FROM live WHERE source_grant_id IS NULL
    UNION ALL
    SELECT g.* FROM live g JOIN chain s
      ON s.project_id=g.project_id AND s.id=g.source_grant_id AND s.can_delegate=1
  )
SELECT * FROM chain;

-- 可供新申请选择的上层。状态只影响当前能否办理，既有下放授权的有效性另查上面的视图。
CREATE VIEW delegation_option AS
SELECT a.project_id,a.issue_id AS applicant_id,a.depth,a.ancestor_id AS approver_issue_id,
       i.owner_id AS approver_id,g.id AS source_grant_id,g.environment_id,g.operation,
       g.resource,g.expires_at
FROM issue_ancestor a
JOIN issue i ON i.project_id=a.project_id AND i.id=a.ancestor_id
JOIN participant p ON p.project_id=i.project_id AND p.id=i.owner_id
JOIN effective_grant g ON g.project_id=i.project_id AND g.issue_id=i.id
WHERE g.can_delegate=1 AND p.enabled=1 AND i.state IN ('active','resolved');

CREATE TRIGGER direct_authority BEFORE INSERT ON access_grant
WHEN NEW.source_grant_id IS NULL AND NOT EXISTS (
  SELECT 1 FROM project j JOIN participant p ON p.project_id=j.id
  WHERE j.id=NEW.project_id AND p.human_id=NEW.approved_by AND p.enabled=1
    AND (p.id=j.creator_id OR EXISTS (
      SELECT 1 FROM project_permission m WHERE m.project_id=j.id
        AND m.person_id=p.id AND m.action='grant_resources'))
)
BEGIN SELECT RAISE(ABORT,'human resource administrator required'); END;

-- 下放时核验来源、上层负责人、资源、操作、期限。负责人可以少授或禁止继续下放。
CREATE TRIGGER delegation_scope BEFORE INSERT ON access_grant
WHEN NEW.source_grant_id IS NOT NULL AND NOT EXISTS (
  SELECT 1 FROM delegation_option d JOIN access_grant g ON g.id=d.source_grant_id
  WHERE d.project_id=NEW.project_id AND d.applicant_id=NEW.issue_id
    AND d.source_grant_id=NEW.source_grant_id AND d.approver_id=NEW.approved_by
    AND d.environment_id=NEW.environment_id AND d.operation=NEW.operation
    AND d.resource=NEW.resource AND g.granted_at<=NEW.granted_at
    AND (d.expires_at IS NULL OR NEW.expires_at<=d.expires_at)
)
BEGIN SELECT RAISE(ABORT,'source, issuer or scope invalid'); END;

CREATE TRIGGER requested_grant BEFORE INSERT ON access_grant
WHEN NEW.request_id IS NOT NULL AND NOT EXISTS (
  SELECT 1 FROM request r WHERE r.project_id=NEW.project_id AND r.id=NEW.request_id
    AND r.issue_id=NEW.issue_id AND r.kind='grant' AND r.stage IN ('open','processing')
    AND r.source_grant_id IS NEW.source_grant_id
    AND (r.to_person_id IS NULL OR r.to_person_id=NEW.approved_by)
    AND r.environment_id=NEW.environment_id AND r.resource=NEW.resource
    AND r.operation=NEW.operation
    AND (r.requested_until IS NULL OR NEW.expires_at<=r.requested_until)
)
BEGIN SELECT RAISE(ABORT,'request closed or terms mismatch'); END;

-- 只允许一次撤销。范围、审批人、来源和期限是历史事实，改变条件时另行签发。
CREATE TRIGGER grant_fixed BEFORE UPDATE ON access_grant
WHEN OLD.revoked_at IS NOT NULL OR NEW.revoked_at IS NULL
  OR NEW.id<>OLD.id OR NEW.project_id<>OLD.project_id OR NEW.issue_id<>OLD.issue_id
  OR NEW.environment_id<>OLD.environment_id OR NEW.operation<>OLD.operation
  OR NEW.resource<>OLD.resource OR NEW.approved_by<>OLD.approved_by
  OR NEW.granted_at<>OLD.granted_at OR NEW.expires_at IS NOT OLD.expires_at
  OR NEW.source_grant_id IS NOT OLD.source_grant_id OR NEW.can_delegate<>OLD.can_delegate
  OR NEW.request_id IS NOT OLD.request_id
BEGIN SELECT RAISE(ABORT,'grants may only be revoked'); END;
CREATE TRIGGER grant_no_delete BEFORE DELETE ON access_grant
BEGIN SELECT RAISE(ABORT,'revoke rather than delete'); END;

-- 从授权取目标分支，从成果版本取新提交。只有显式应用才生成记录。
CREATE TABLE apply_operation (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL,
  executor_id INTEGER NOT NULL,       -- 执行问题，允许和成果来源问题不同
  grant_id INTEGER NOT NULL,
  artifact_id INTEGER NOT NULL,
  event_id INTEGER NOT NULL,
  expected_old TEXT NOT NULL,
  stage TEXT NOT NULL DEFAULT 'pending' CHECK (stage IN ('pending','applied','failed','unknown')),
  finished_at INTEGER,
  detail TEXT,
  CHECK ((stage IN ('applied','failed')) = (finished_at IS NOT NULL)),
  UNIQUE (project_id, event_id),
  FOREIGN KEY (project_id, executor_id, grant_id)
    REFERENCES access_grant(project_id, issue_id, id),
  FOREIGN KEY (project_id, artifact_id) REFERENCES note(project_id, id),
  FOREIGN KEY (project_id, event_id) REFERENCES activity(project_id, id)
);

-- 入队只接受有效的应用权限和具体成果版本。写入前服务还要重新核验。
CREATE TRIGGER apply_precondition BEFORE INSERT ON apply_operation
WHEN NOT EXISTS (
  SELECT 1 FROM effective_grant g
  JOIN note n ON n.project_id=g.project_id AND n.id=NEW.artifact_id AND n.kind='artifact'
  JOIN issue i ON i.project_id=g.project_id AND i.id=g.issue_id
  WHERE g.project_id=NEW.project_id AND g.issue_id=NEW.executor_id
    AND g.id=NEW.grant_id AND g.operation='apply' AND i.state IN ('active','resolved')
)
BEGIN SELECT RAISE(ABORT,'effective apply grant and artifact required'); END;

-- 两个面向工作页的查询，不复制业务状态。
CREATE VIEW pending_request AS
SELECT r.*, coalesce(r.to_person_id, t.owner_id) AS recipient_id
FROM request AS r LEFT JOIN issue AS t
  ON t.project_id = r.project_id AND t.id = r.to_issue_id
WHERE r.stage IN ('open','processing');

CREATE VIEW resolution_review AS
SELECT project_id, id AS issue_id, owner_id, resolved_rev, definition_rev
FROM issue WHERE state = 'resolved' AND resolved_rev <> definition_rev;

PRAGMA user_version = 2;
COMMIT;
