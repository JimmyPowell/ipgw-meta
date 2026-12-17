import assert from "node:assert/strict";
import test from "node:test";
import { recovery, paused, triggerTargets, triggerResult } from "../src/lib/keepalive.ts";

test("recovery is specific and blocked targets are never counted as accepted", () => {
  const a = {rule:{id:"a",enabled:true,name:"校园网"},state:"paused_auth_error",last_help_id:"SRUN-ARREARAGE-001"};
  const b = {rule:{id:"b",enabled:true,auto_switch:true},state:"paused_conflict",conflict_rule_id:"a",lock_reason:"duplicate_rule"};
  const snap = {rules:[a,b,{rule:{id:"c",enabled:false}}]};
  assert.match(recovery(a,snap),/充值不会/);
  assert.match(recovery(b,snap),/校园网/);
  assert.match(triggerResult(snap),/已受理 1 条，受阻 1 条/);
  assert.equal(triggerTargets(snap,"a").length,1);
  assert.equal(paused({...a,state:"error"}),true);
});
