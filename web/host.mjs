import {$,show,text,toast,clock} from './common.mjs'

const token=location.hash.slice(1)||sessionStorage.getItem('qiping')
if(token){sessionStorage.setItem('qiping',token);history.replaceState(null,'','/')}
let current={},busy=false,ended=false,deviceKey='',grantID=''
async function connectTo(id){
  if(document.getElementById('remoteFrame'))return
  const result=await call('connect',{id})
  if(!result?.ticket)return
  const frame=document.createElement('iframe')
  frame.id='remoteFrame';frame.title='远程桌面';frame.allowFullscreen=true
  frame.src='/viewer#'+result.ticket
  const close=e=>{
    if(e.origin!==location.origin||e.source!==frame.contentWindow||e.data?.type!=='disconnected')return
    window.removeEventListener('message',close);frame.remove();toast(e.data.reason||'远程连接已结束')
  }
  window.addEventListener('message',close);document.body.append(frame);frame.focus()
}
function renderNetwork(s){
  const m=s.mesh, list=m?.devices||[], online=m?.status==='online'
  text('networkTitle',online?`个人网络 · ${m.account||'已连接'}`:'个人网络')
  let description='在两台电脑上登录同一个 Tailscale 账号，跨网络连接自己的设备。'
  if(m)description=m.message||'正在连接 Tailscale…'
  if(m?.login)description='请在 Tailscale 官网授权本机，完成后返回此页。'
  if(online)description=list.length?'可连接同一账号的电脑，或提前允许指定设备连接本机。':'已联网。请在另一台电脑运行栖屏，用同一账号开启个人网络。'
  text('networkText',description);show('authorize',m?.login)
  text('networkButton',m?'断开网络':'开启个人网络');$('networkButton').classList.toggle('secondary',!!m)
  show('grantStatus',s.grant)
  if(s.grant)text('grantInfo',`${s.grant.name} 可在 ${new Date(s.grant.expires).toLocaleTimeString()} 前连接一次 · ${s.grant.control?'键鼠控制':'仅观看'}`)
  const key=JSON.stringify([list,!!s.peer,!!s.url,!!s.grant]);if(key===deviceKey)return
  deviceKey=key;$('devices').replaceChildren()
  for(const d of list){
    const row=document.createElement('div'),info=document.createElement('div'),title=document.createElement('strong'),detail=document.createElement('span')
    row.className='row device-row';title.textContent=d.name;detail.textContent=`${d.os} · ${d.online?'在线':'离线'} · ${d.id.slice(-6)}`
    info.append(title,detail);row.append(info)
    if(!s.peer&&!s.url&&!s.grant){
      const grant=document.createElement('button');grant.className='quiet';grant.textContent='预授权'
      grant.onclick=()=>{grantID=d.id;text('grantName',`${d.name}（${d.id.slice(-6)}）`);$('grantControl').checked=false;$('grantDialog').showModal()};row.append(grant)
    }
    const connect=document.createElement('button');connect.className='secondary';connect.textContent='连接';connect.disabled=!d.online
    connect.onclick=()=>connectTo(d.id);row.append(connect);$('devices').append(row)
  }
}
function render(s){
  const p=s.peer, live=p?.live, pending=p&&!live
  if(p?.id!==current.peer?.id){$('allowWake').checked=$('clipboard').checked=$('control').checked=false;permissionLabel()}
  if(s.addresses.join()!==current.addresses?.join()){
    const old=$('address').value
    $('address').replaceChildren(...s.addresses.map(a=>new Option(a==='127.0.0.1'?'仅本机测试':a,a)))
    if(s.addresses.includes(old))$('address').value=old
    $('address').onchange()
  }
  current=s
  renderNetwork(s)
  show('error',false);show('idle',!s.url&&!p);show('pair',s.url&&!p);show('session',p);show('request',pending);show('stop',s.url||p);show('accept',pending);show('granted',live);show('wakePermission',!s.personalSession)
  $('start').disabled=!!s.grant
  $('hero').classList.toggle('pairing',!!s.url&&!p)
  $('status').classList.toggle('on',!!(s.url||p||s.grant))
  text('device',s.name);text('platform',`本机设备   /   ${s.os==='windows'?'Windows':'Linux'} `)
  text('status',live?'正在共享':pending?'等待确认':s.url?'等待连接':s.grant?'已预授权':'共享已关闭')
  text('safe',s.grant?'已允许指定设备连接一次。请保持本页打开，如需扫码请先撤销预授权。':s.personalSession?'正在使用个人网络，请保持本页打开。':s.url?'请保持本页打开。仅向信任的设备授权，配对码只可使用一次。':'共享已关闭，其他设备无法查看你的桌面。')
  text('stop',live?'结束共享':pending?'拒绝连接':'停止配对')
  if(p){
    text('peerAddress',p.addr+(live?' · 已连接':' · 请求连接'));text('duration',clock(live?p.seconds:p.remaining))
    text('granted',`${p.control?'可控制键鼠':'仅观看'}${p.clipboard?' · 可写入剪贴板':''}${p.wake?' · 可唤醒一次':''}  ·  剩余 ${clock(p.remaining)}`)
  }
  text('remaining',clock(s.remaining));text('pin',s.pin.slice(0,3)+' '+s.pin.slice(3));text('url',s.url)
  if(s.qr&&$('qr').getAttribute('src')!==s.qr)$('qr').src=s.qr
  if(!s.qr)$('qr').removeAttribute('src')
  text('fingerprint',s.fingerprint);text('countdown',s.awake?clock(s.awake):'未开启');text('awake',s.awake?'停止':'开启');$('minutes').disabled=!!s.awake
}
async function call(action='state',data={}){
  if(ended||busy&&action==='state')return
  if(busy){await new Promise(resolve=>setTimeout(resolve,80));return call(action,data)}
  busy=true
  try{
    const res=await fetch('/api',{method:'POST',headers:{'X-Qiping':token||'','Content-Type':'application/json'},body:JSON.stringify({action,...data}),signal:AbortSignal.timeout(10000)})
    if(!res.ok)throw Error(await res.text())
    const result=await res.json();render(result)
    if(action==='wake')toast('已发送唤醒包，请在目标设备上确认开机状态')
    return result
  }catch(e){
    if(action==='state'){show('error',true);text('error',token?'控制台连接中断，请从启动窗口重新打开。':'此链接缺少本机凭据，请使用启动窗口中的完整地址。');text('status','已离线')}
    else toast(e.message)
  }finally{busy=false}
}
function permissionLabel(){text('accept',$('control').checked?'允许控制':$('clipboard').checked?'允许观看和写入':'允许观看')}
$('control').onchange=$('clipboard').onchange=permissionLabel
$('address').onchange=()=>text('hint',$('address').value==='127.0.0.1'?'仅这台电脑能访问此地址。手机连接请改用局域网地址。':'仅限同一局域网，连接前需在本机确认。')
$('start').onclick=()=>call('start',{addr:$('address').value})
$('authorize').onclick=()=>call('login')
$('networkButton').onclick=()=>{
  if(!current.mesh)return call('personal')
  if(confirm('断开个人网络会结束跨网会话并撤销预授权。保留本机登录状态，确认断开？'))call('disconnect')
}
$('closeGrant').onclick=()=>$('grantDialog').close()
$('revoke').onclick=()=>call('revoke')
$('grantForm').onsubmit=async e=>{
  e.preventDefault();$('grantDialog').close()
  await call('grant',{id:grantID,minutes:Number($('grantMinutes').value),control:$('grantControl').checked})
}
$('accept').onclick=()=>{
  const mac=$('allowWake').checked?$('mac').value.trim():''
  if($('allowWake').checked&&!mac)return toast('请在下方远程开机工具中先填写目标 MAC 地址')
  return call('accept',{id:current.peer?.id,control:$('control').checked,clipboard:$('clipboard').checked,mac})
}
$('refresh').onclick=()=>call('refresh');$('stop').onclick=()=>call('stop')
$('copy').onclick=async()=>{try{await navigator.clipboard.writeText(current.url);toast('连接地址已复制')}catch{toast('请手动复制连接地址')}}
$('awake').onclick=()=>call('awake',{minutes:current.awake?0:Number($('minutes').value)})
$('wol').onsubmit=e=>{e.preventDefault();call('wake',{mac:$('mac').value.trim(),addr:$('address').value})}
$('guide').onclick=()=>$('help').showModal()
$('quit').onclick=async()=>{if(confirm('退出栖屏将断开共享并停止保持唤醒。确认退出？')&&await call('quit')){ended=true;sessionStorage.removeItem('qiping');document.body.textContent='栖屏已退出，可以关闭此页面。'}}
call();setInterval(()=>call(),1300)
