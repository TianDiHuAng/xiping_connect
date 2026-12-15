export const $=id=>document.getElementById(id)
export const show=(id,on)=>{$(id).hidden=!on}
export const text=(id,v)=>{$(id).textContent=v}
export function clock(s){return [Math.floor(s/3600),Math.floor(s/60)%60,s%60].slice(s>=3600?0:1).map(n=>String(n).padStart(2,'0')).join(':')}
let toastTimer
export function toast(message){
  text('toast',message);show('toast',true);clearTimeout(toastTimer)
  toastTimer=setTimeout(()=>show('toast',false),3600)
}
const icons={
  monitor:'M5 4h14q2 0 2 2v10H3V6q0-2 2-2zm7 12v4m-4 0h8',
  power:'M12 2v10M7 5a9 9 0 1 0 10 0',
  moon:'M20.5 14A9 9 0 0 1 10 3.5 9 9 0 1 0 20.5 14zM16 5v5m-2.5-2.5h5M21 2v2m-1-1h2',
  shield:'M12 2l8 3v6q0 7-8 11-8-4-8-11V5zm-4 9 3 3 5-5',
  arrow:'M4 12h16m-6-6 6 6-6 6',
  info:'M12 21a9 9 0 1 1 0-18 9 9 0 0 1 0 18zm0-10v5m0-9v.5',
  link:'M9 15l6-6M7 11l-2 2a4.25 4.25 0 0 0 6 6l2-2m-2-10 2-2a4.25 4.25 0 0 1 6 6l-2 2',
  keyboard:'M3 5h18v14H3zm4 4h.2m3 0h.2m3 0h.2m3 0h.2M7 12h.2m3 0h.2m3 0h.2m3 0h.2M9 15h6',
  expand:'M3 9V3h6m6 0h6v6m0 6v6h-6m-6 0H3v-6',
  close:'M6 6l12 12M6 18 18 6',
  refresh:'M20 10a8 8 0 1 0-1 7m1-13v6h-6',
  sliders:'M3 7h5m4 0h9M3 17h9m4 0h5M8 5h4v4H8zm4 10h4v4h-4z',
  wifi:'M2 8q10-9 20 0M5 12q7-6 14 0M8 16q4-3.5 8 0m-4 4v-.5',
  copy:'M9 9h11v12H9zM5 16H4V3h11v2',
  pip:'M2 4h20v16H2zm10 8h7v5h-7z',
  leave:'M9 4H4v16h5m0-8h12m-5-5 5 5-5 5'
}
for(const el of document.querySelectorAll('[data-icon]')){
  const svg=document.createElementNS('http://www.w3.org/2000/svg','svg')
  svg.setAttribute('viewBox','0 0 24 24');svg.setAttribute('aria-hidden','true')
  const p=document.createElementNS(svg.namespaceURI,'path');p.setAttribute('d',icons[el.dataset.icon]);svg.append(p);el.prepend(svg)
}
