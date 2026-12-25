"""Offline deployment checks using disposable files and Git repositories."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import unittest
from types import SimpleNamespace
from unittest.mock import Mock, patch

from deploy import dev_project, verify_revision


class Deployment(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        env = patch.dict(os.environ, PATH=str(self.root) + os.pathsep + os.environ['PATH'],
                         GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM='1')
        env.start()
        self.addCleanup(env.stop)

    def runner(self, script):
        cli = self.root / 'docker'
        cli.write_text('#!/bin/sh\nset -eu\n' + script)
        cli.chmod(0o700)

    def test_concurrent_configuration_edit(self):
        path = self.root / 'config.json'
        path.write_bytes(b'{}')
        dev_project.save_config(path, b'{}', {'targets': {}})
        self.assertEqual(json.loads(path.read_text()), {'targets': {}})
        updated = path.read_bytes()
        with self.assertRaisesRegex(SystemExit, 'changed'):
            dev_project.save_config(path, b'{}', {'targets': {'new': {}}})
        self.assertEqual(path.read_bytes(), updated)
        self.assertEqual(list(self.root.iterdir()), [path])

    def sample_repo(self):
        repo = self.root / 'sample'
        def git(*args):
            return subprocess.check_output(['git', '-C', repo, *args], text=True).strip()
        repo.mkdir()
        git('init', '-b', 'main')
        file = repo / 'value'
        file.write_text('committed')
        git('add', 'value')
        git('-c', 'user.name=Test', '-c', 'user.email=test@example.invalid', 'commit', '-m', 'seed')
        return repo, git

    def test_provision_and_repeat(self):
        repo, git = self.sample_repo()
        args = SimpleNamespace(config=self.root / 'settings.json', profile='demo',
                               image='local', repo=self.root / 'isolated.git')
        args.config.write_text(json.dumps({'profiles': {'demo': {'image': 'old'}},
                                           'mcp': 'http://example.invalid'}))
        image = 'sha256:' + 'a' * 64
        self.runner('echo ' + image + '\n')
        client = Mock(base='http://example.invalid')
        registered = dict(me=1, project={'creator_id': 1, 'name': 'CoSolve · 自身开发'},
                          members=[dict(id=2, name='Codex 开发助手', kind='agent',
                                        enabled=True, is_default=True)],
                          environments=[dict(location='cosolve')],
                          issues=[dict(id=3, title='让 CoSolve 持续开发和验证自身', parent_id=None)])
        client.state.side_effect = [{}, dict(registered, members=[], environments=[], issues=[]),
                                    registered, registered, registered]
        client.act.side_effect = [{'project': 1}, {}, {}, {'issue': 3}]
        with patch.object(dev_project, '__file__', str(repo / 'deploy/dev_project.py')):
            dev_project.provision(client, args)
            config = json.loads(args.config.read_text())
            self.assertEqual(config['targets']['cosolve']['checkImage'], image)
            self.assertEqual(dev_project.git(args.repo, 'rev-parse', 'main'), git('rev-parse', 'HEAD'))
            self.assertEqual([c.args[0] for c in client.act.call_args_list],
                             ['project', 'agent', 'register', 'goal'])
            client.act.reset_mock()
            dev_project.provision(client, args)
            client.act.assert_not_called()
            self.assertEqual(json.loads(args.config.read_text()), config)

    def test_revision_stream_and_failure(self):
        repo, git = self.sample_repo()
        file = repo / 'value'
        oid = git('rev-parse', 'HEAD')
        file.write_text('unpublished')
        ref = 'refs/results/' + '0' * len(oid)
        git('update-ref', ref, oid)
        self.runner('cat > "$0.tar"\nexit "$RUN_STATUS"\n')
        archive = self.root / 'docker.tar'
        with self.assertRaisesRegex(ValueError, 'does not match'):
            verify_revision.verify(repo, ref, 'fixture', 'quick')
        self.assertFalse(archive.exists())
        os.environ['RUN_STATUS'] = '0'
        verify_revision.verify(repo, 'refs/heads/main', 'fixture', 'quick')
        with tarfile.open(archive) as stream:
            self.assertEqual(stream.getnames(), ['value'])
            self.assertEqual(stream.extractfile('value').read(), b'committed')
        os.environ['RUN_STATUS'] = '1'
        with self.assertRaisesRegex(SystemExit, 'Verification failed'):
            verify_revision.verify(repo, 'HEAD', 'fixture', 'all')
        self.assertEqual(git('rev-parse', 'HEAD'), oid)
        self.assertEqual(file.read_text(), 'unpublished')

    def test_image_build_context(self):
        archive = self.root / 'toolchain'
        archive.write_bytes(b'fixture')
        modules = self.root / 'modules'
        modules.mkdir()
        (modules / 'unlisted.zip').write_bytes(b'ignored')
        report = self.root / 'docker.files'
        self.runner('find "$5" -type f -printf "%P\\n" > "$0.files"\n')
        args = [sys.executable, 'deploy/dev_image.py', '--go-archive', archive,
                '--module-downloads', modules, '--sha256']
        failure = subprocess.run([*args, 'bad'], capture_output=True)
        self.assertNotEqual(failure.returncode, 0)
        self.assertIn(b'checksum', failure.stderr)
        self.assertFalse(report.exists())
        subprocess.run([*args, hashlib.sha256(archive.read_bytes()).hexdigest()], check=True)
        self.assertEqual(set(report.read_text().splitlines()), {
            'go-linux.tgz', 'go.mod', 'go.sum', 'package.json', 'package-lock.json',
            'Dockerfile', 'selfcheck.sh'})
