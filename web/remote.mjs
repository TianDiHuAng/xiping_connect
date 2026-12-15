import {$,show,text,toast} from './common.mjs'
import {layout,point,frameWidth} from './mapping.mjs'

const stage=$('stage'), canvas=$('screen'), ctx=canvas.getContext('2d'), video=$('video')
const personal=location.pathname==='/viewer'
const ticket=personal?location.hash.slice(1):''
if(personal)history.replaceState(null,'','/viewer')
const clamp=n=>Math.max(0,Math.min(1,n))
let ws,session,screen=0,view,px=.5,py=.5,frameCount=0,frameTime=0,waiting=false,reason=''
let mode=localStorage.getItem('fit')==='fill'?'fill':'fit'
$('quality').value=localStorage.getItem('quality')||'74'
let requestedScreen,paintedScreen
const send=data=>{
  if(data.kind&&data.kind!=='frame'&&paintedScreen!==screen)return
  if(ws?.readyState===1)ws.send(JSON.stringify({screen,...data}))
}
function resize(){
  if(!session)return
  const [w,h]=session.screens[screen]
  view=layout(stage.clientWidth,stage.clientHeight,w,h,mode,px,py)
  for(const [k,n] of Object.entries(view))canvas.style[k]=n+'px'
  text('fit',mode==='fit'?'铺满':'完整')
}
new ResizeObserver(resize).observe(stage)
function frame(){
  if(!session||waiting)return
  const quality=Number($('quality').value)
  const width=quality===90?2560:frameWidth(view.width,devicePixelRatio,quality===50?960:1920)
  requestedScreen=screen;waiting=true;send({kind:'frame',width,quality})
}
function connected(data){
  session=data;screen=0;waiting=false;frameCount=0;frameTime=performance.now();px=py=.5
  paintedScreen=null;show('wake',data.wake);$('keys').disabled=true
  show('login',false);show('viewer',true);show('keys',data.control||data.clipboard);show('type',data.control);show('shortcuts',data.control);show('gestures',data.control);show('write',data.clipboard)
  show('full',document.fullscreenEnabled);show('pip',document.pictureInPictureEnabled&&canvas.captureStream)
  text('mode',data.control?'可控制':'仅观看');text('stats','连接中');$('code').value=''
  $('monitor').replaceChildren(...data.screens.map(([w,h],i)=>new Option(`屏幕 ${i+1} · ${w} × ${h}`,i)))
  resize();frame()
}
function reset(){
  if(personal&&parent!==window)parent.postMessage({type:'disconnected',reason},location.origin)
  session=null;ws=null;waiting=false;touches.clear();gesture=null
  $('display').close();$('keyboard').close();$('content').value=''
  if(document.fullscreenElement)document.exitFullscreen().catch(()=>{})
  if(document.pictureInPictureElement)document.exitPictureInPicture().catch(()=>{})
  stopPip()
  ctx.clearRect(0,0,canvas.width,canvas.height);show('viewer',false);show('login',true)
  show('cancel',false);show('submit',!personal);$('code').disabled=false;text('tip',reason||(personal?'连接已结束。请返回「我的设备」重新连接。':'连接已结束。请在电脑上重新开启配对。'))
}
$('connect').onsubmit=e=>{
  e.preventDefault();if(ws)return
  reason='';const socket=new WebSocket(personal?`ws://${location.host}/link`:`wss://${location.host}/ws`);ws=socket
  text('tip','正在连接电脑…');show('cancel',true);show('submit',false);$('code').disabled=true
  socket.onopen=()=>send(personal?{ticket}:{pin:$('code').value})
  socket.onmessage=async e=>{
    if(typeof e.data==='string'){
      const data=JSON.parse(e.data)
      switch(data.kind){
        case 'unavailable':reason=data.message;break
        case 'denied':reason='配对码无效、已过期或设备正忙。';break
        case 'waiting':text('tip','请在电脑上确认本次连接，等待时间为 60 秒。');break
        case 'ready':connected(data);break
        case 'captureError':reason='无法获取桌面画面。'+data.message;break
        case 'error':toast(data.message);break
        case 'sent':toast('已发送至电脑');break
        case 'woke':toast('已发送唤醒包');show('wake',false);break
      }
      return
    }
    try{
      const bitmap=await createImageBitmap(e.data)
      if(socket!==ws||!session){bitmap.close();return}
      if(requestedScreen!==screen){bitmap.close();waiting=false;frame();return}
      if(canvas.width!==bitmap.width||canvas.height!==bitmap.height){canvas.width=bitmap.width;canvas.height=bitmap.height}
      ctx.drawImage(bitmap,0,0);bitmap.close()
      paintedScreen=screen;$('keys').disabled=false
      frameCount++;const elapsed=performance.now()-frameTime
      if(elapsed>=1000){text('stats',`${canvas.width}×${canvas.height} · ${Math.round(frameCount*1000/elapsed)} fps`);frameTime=performance.now();frameCount=0}
      waiting=false;frame()
    }catch{reason='浏览器无法解码画面，请尝试新版浏览器。';socket.close()}
  }
  socket.onclose=reset
  socket.onerror=()=>{reason=personal?'无法连接，请检查个人网络。':'无法连接，请检查局域网和电脑端共享状态。'}
}
$('cancel').onclick=$('leave').onclick=()=>ws?.close()
if(personal){
  show('code',false);show('submit',false);document.querySelector('#login .safety').hidden=true
  if(ticket)$('connect').onsubmit({preventDefault(){}})
  else text('tip','请返回「我的设备」重新连接。')
}
window.addEventListener('pagehide',()=>ws?.close())
$('fit').onclick=()=>{mode=mode==='fit'?'fill':'fit';px=py=.5;localStorage.setItem('fit',mode);resize();if(mode==='fill')toast('已铺满，双指拖动查看边缘')}
$('monitor').onchange=()=>{
  release();screen=Number($('monitor').value);paintedScreen=null;$('keys').disabled=true
  ctx.clearRect(0,0,canvas.width,canvas.height);text('stats','正在切换');px=py=.5;resize();$('display').close()
}
$('wake').onclick=()=>{if(paintedScreen===screen&&confirm('向主机指定的电脑发送一次唤醒包？')){send({kind:'wake'});$('display').close()}}
$('quality').onchange=()=>localStorage.setItem('quality',$('quality').value)
$('full').onclick=async()=>{try{if(document.fullscreenElement)await document.exitFullscreen();else await $('viewer').requestFullscreen()}catch{toast('浏览器未允许全屏')}}
$('settings').onclick=()=>$('display').showModal()
$('keys').onclick=()=>{$('keyboard').showModal();$('content').focus()}
$('pip').onclick=async()=>{
  try{if(document.pictureInPictureElement){await document.exitPictureInPicture();return}
    stopPip()
    video.srcObject=canvas.captureStream(20);await video.play();await video.requestPictureInPicture();$('display').close()
  }catch{stopPip();$('display').close();toast('当前浏览器无法开启画中画')}
}
function stopPip(){video.srcObject?.getTracks().forEach(t=>t.stop());video.srcObject=null}
video.onleavepictureinpicture=stopPip
const keys=['Escape','Tab','Backspace','Enter','ArrowLeft','ArrowUp','ArrowDown','ArrowRight','Home','End','PageUp','PageDown','Delete','Insert']
for(const [i,label] of ['Esc','Tab','退格','回车','←','↑','↓','→','上滚','下滚'].entries()){
  const btn=document.createElement('button');btn.textContent=label;btn.className='secondary'
  btn.onclick=()=>send(i<8?{kind:'key',key:keys[i]}:{kind:'scroll',x:.5,y:.5,delta:i===8?3:-3})
  $('shortcuts').append(btn)
}
for(const [id,kind] of [['write','clipboard'],['type','text']])$(id).onclick=()=>{
  if(!$('content').value)return toast('请输入要发送的文字')
  send({kind,text:$('content').value});$('content').value='';$('keyboard').close()
}
stage.addEventListener('keydown',e=>{
  if(e.key==='Tab'||!session?.control||document.querySelector('dialog[open]')||e.ctrlKey||e.metaKey||e.altKey||e.isComposing)return
  if(keys.includes(e.key))send({kind:'key',key:e.key})
  else if(e.key.length===1)send({kind:'text',text:e.key})
  else return
  e.preventDefault()
})
const touches=new Map();let gesture=null,lastMove=0
function position(e){const b=stage.getBoundingClientRect();return point(view,e.clientX-b.left,e.clientY-b.top)}
function release(){if(gesture?.drag)send({kind:'up',...gesture.last});gesture=null}
stage.oncontextmenu=e=>e.preventDefault()
stage.onpointerdown=e=>{
  if(!session||paintedScreen!==screen)return
  stage.focus({preventScroll:true})
  stage.setPointerCapture(e.pointerId);touches.set(e.pointerId,[e.clientX,e.clientY])
  if(touches.size>1){release();return}
  const start=position(e);if(!start||!session.control)return
  gesture={start,last:start,x:e.clientX,y:e.clientY,time:performance.now(),right:e.button===2,drag:false}
}
stage.onpointermove=e=>{
  if(!session)return
  const prev=touches.get(e.pointerId)
  if(prev)touches.set(e.pointerId,[e.clientX,e.clientY])
  if(touches.size>1&&prev){
    if(view.width-stage.clientWidth>1)px=clamp(px-(e.clientX-prev[0])/(2*(view.width-stage.clientWidth)))
    if(view.height-stage.clientHeight>1)py=clamp(py-(e.clientY-prev[1])/(2*(view.height-stage.clientHeight)))
    resize();return
  }
  const pos=position(e);if(!session.control||!pos)return
  if(gesture){
    if(!gesture.drag&&Math.hypot(e.clientX-gesture.x,e.clientY-gesture.y)>5&&!gesture.right){send({kind:'down',...gesture.start});gesture.drag=true}
    gesture.last=pos
  }
  if((gesture?.drag||!prev&&e.pointerType==='mouse')&&performance.now()-lastMove>25){send({kind:'move',...pos});lastMove=performance.now()}
}
stage.onpointerup=e=>{
  touches.delete(e.pointerId)
  if(!gesture)return
  if(!gesture.drag)send({kind:gesture.right||performance.now()-gesture.time>550?'right':'click',...gesture.start})
  release()
}
stage.onpointercancel=e=>{touches.delete(e.pointerId);release()}
window.addEventListener('blur',()=>{touches.clear();release()})
stage.addEventListener('wheel',e=>{e.preventDefault();if(!session?.control)return;const pos=position(e);if(pos&&e.deltaY)send({kind:'scroll',delta:-Math.sign(e.deltaY)*2,...pos})},{passive:false})
