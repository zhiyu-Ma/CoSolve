// Keep source maps in memory, outside the embedded application. Only match the
// exact script text exercised by Chromium, including across full page reloads.
import assert from 'node:assert/strict'
import {decode} from '@jridgewell/sourcemap-codec'
import {readFileSync,writeFileSync} from 'node:fs'
import {build} from 'vite'

export async function desktopCoverage(merge=false){
 const {output}=await build({root:'web',build:{outDir:'out',write:false,sourcemap:'hidden'}})
 const chunks=output.filter(o=>o.type==='chunk')
 const report='.local/desktop-lines.json'
 const files=new Map()
 const buildId=chunks.map(c=>c.fileName)
 if(merge){
  const previous=JSON.parse(readFileSync(report,'utf8'))
  assert.deepEqual(previous.buildId,buildId)
  for(const [path,lines] of previous.files)files.set(path,new Map(lines))
 }
 let matched=false
 const start=page=>page.coverage.startJSCoverage()
 async function collect(page){
  const entries=await page.coverage.stopJSCoverage()
  for(const {fileName,code,map} of chunks){
   const hits=new Uint8Array(code.length)
   for(const script of entries){
    if(!script.url.endsWith('/'+fileName))continue
    assert.equal(script.source===code,true,'Coverage build differs from '+fileName)
    matched=true
    // V8 ranges are nested. A skipped inner block overrides its caller.
    const ranges=script.functions.flatMap(f=>f.ranges)
    ranges.sort((a,b)=>a.startOffset-b.startOffset||b.endOffset-a.endOffset)
    const run=new Uint8Array(code.length)
    for(const r of ranges)run.fill(Number(r.count>0),r.startOffset,r.endOffset)
    for(let i=0;i<run.length;i++)hits[i]|=run[i]
   }
   let offset=0
   const lines=code.split('\n')
   for(const [index,segments] of decode(map.mappings).entries()){
    for(const [column,source,line] of segments){
     const path=map.sources[source]
     if(!path||path.includes('node_modules')||!path.match(/\.(vue|ts)$/))continue
     if(!files.has(path))files.set(path,new Map())
     const coverage=files.get(path)
     coverage.set(line,coverage.get(line)||hits[offset+column])
    }
    offset+=lines[index].length+1
   }
  }
 }
 return {
  start,
  async reload(page){
   // Chromium discards execution counts when a document is destroyed.
   await collect(page)
   await start(page)
   await page.reload()
  },
  async finish(...pages){
   for(const page of pages)await collect(page)
   assert.ok(matched,'No matching browser scripts')
   writeFileSync(report,JSON.stringify({buildId,files:[...files].map(([path,lines])=>[path,[...lines]])}))
   const totals=[...files].map(([path,lines])=>({
    file:path.split('/').at(-1),covered:[...lines.values()].filter(Boolean).length,mapped:lines.size
   }))
   console.table(totals)
   const covered=totals.reduce((n,f)=>n+f.covered,0)
   const mapped=totals.reduce((n,f)=>n+f.mapped,0)
   assert.ok(covered>0,'No matching desktop coverage')
   console.log('Desktop mapped lines',covered,'/',mapped,(100*covered/mapped).toFixed(1)+'%')
   if(merge)assert.ok(covered/mapped>=.80,'Browser mapped line coverage below 80%')
  }
 }
}
