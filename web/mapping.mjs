export function layout(w,h,sw,sh,mode,px=.5,py=.5){
  const scale=(mode==='fill'?Math.max:Math.min)(w/sw,h/sh)
  const width=sw*scale, height=sh*scale
  return {width,height,left:(w-width)*(width>w?px:.5),top:(h-height)*(height>h?py:.5)}
}
export function point(rect,x,y){
  x=(x-rect.left)/rect.width
  y=(y-rect.top)/rect.height
  return x>=0&&x<=1&&y>=0&&y<=1?{x,y}:null
}
export function frameWidth(width,dpr,limit){
  return Math.min(limit,Math.max(480,Math.round(width*dpr)))
}
