import test from 'node:test'
import assert from 'node:assert/strict'
import {layout, point, frameWidth} from './web/mapping.mjs'

test('ignore letterbox taps',()=>{
 const r=layout(400,800,1600,900,'fit')
 assert.equal(point(r,20,100),null)
 assert.deepEqual(point(r,200,400),{x:.5,y:.5})
})
test('map crop and pan back to the desktop',()=>{
 const r=layout(400,800,1600,800,'fill')
 assert.deepEqual(point(r,0,0),{x:.375,y:0})
 assert.deepEqual(point(layout(400,800,1600,800,'fill',1,0),400,800),{x:1,y:1})
})
test('respect device pixel ratio and bandwidth limit',()=>{
 assert.equal(frameWidth(390,3,1600),1170)
 assert.equal(frameWidth(1440,3,1920),1920)
})
