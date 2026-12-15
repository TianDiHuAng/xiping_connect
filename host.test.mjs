import test from 'node:test'
import assert from 'node:assert/strict'

test('exit during a state poll waits for a confirmed shutdown',async()=>{
  const controls=new Map()
  globalThis.document={body:{textContent:''},querySelectorAll:()=>[],getElementById(id){
    if(!controls.has(id))controls.set(id,{classList:{toggle(){}},replaceChildren(){},removeAttribute(){}})
    return controls.get(id)
  }}
  globalThis.location={hash:'#test'};globalThis.history={replaceState(){}};globalThis.confirm=()=>true
  globalThis.sessionStorage={setItem(){},removeItem(){}};globalThis.Option=class{}
  const interval=globalThis.setInterval;globalThis.setInterval=()=>{}
  const poll=Promise.withResolvers(),actions=[]
  globalThis.fetch=async(_,req)=>{
    const {action}=JSON.parse(req.body);actions.push(action)
    if(action==='state')await poll.promise
    return {ok:true,json:async()=>({addresses:['127.0.0.1'],pin:'',url:''})}
  }
  await import('./web/host.mjs');globalThis.setInterval=interval
  const done=controls.get('quit').onclick();poll.resolve();await done
  assert.deepEqual(actions,['state','quit']);assert.match(document.body.textContent,/已退出/)
})
