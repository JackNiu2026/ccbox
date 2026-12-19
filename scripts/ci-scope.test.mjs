import test from 'node:test';
import assert from 'node:assert/strict';
import {classify} from './ci-scope.mjs';
test('narrow only isolated UI or single platform changes',()=>{
  assert.equal(classify(['ui/src/main.jsx']),'ui');
  assert.equal(classify(['packaging/windows/a','desktop/windows/b']),'windows');
  for(const paths of [[],['VERSION'],['ui/src/main.jsx','internal/workbench/server.go'],['desktop/CCBox.swift'],['desktop/windows/b','desktop/linux/c'],['.github/workflows/ci.yml']]) assert.equal(classify(paths),'all');
});
