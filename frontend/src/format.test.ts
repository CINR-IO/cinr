import {test} from 'node:test';
import assert from 'node:assert/strict';
import {formatProgress,categoryIDs} from './format.ts';
test('progress handles invalid and out of range client values',()=>{assert.equal(formatProgress(NaN),'0%');assert.equal(formatProgress(1.2),'100%');assert.equal(formatProgress(-1),'0%');assert.equal(formatProgress(.525),'53%')});
test('category mapping removes duplicates and invalid IDs',()=>{assert.deepEqual(categoryIDs('2000,5000,5000,abc,-1,0,1.2'),[2000,5000])});
