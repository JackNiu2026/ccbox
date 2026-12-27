import test from "node:test";
import assert from "node:assert/strict";
import { hiddenCampaigns, hideCampaign, visibleCards, showRecommendations } from "./promotion-state.mjs";

test("promotion slot only appears when browsing all products", () => {
  const view = { search: "", pending: [] };
  assert.ok(showRecommendations(view));
  for (const override of [
    { search: "x" },
    { current: "licenses" },
    { paused: true },
    { pending: [{}] },
    { checking: true },
    { busy: true },
  ]) {
    assert.equal(showRecommendations({ ...view, ...override }), false);
  }
});
test("dismissed promotions persist without touching other preferences", () => {
  const data = new Map([["existing", "abc"]]);
  const storage = { getItem: (k) => data.get(k), setItem: (k, v) => data.set(k, v) };
  assert.deepEqual(hiddenCampaigns(storage), []);
  const feed = { cards: [{ id: "one", until: 99 }, { id: "two" }, { id: "three" }] };
  assert.equal(visibleCards(feed, [], 1).length, 2);
  hideCampaign(storage, [], "two");
  assert.deepEqual(hiddenCampaigns(storage), ["two"]);
  assert.deepEqual(visibleCards(feed, hiddenCampaigns(storage), 99), [{ id: "three" }]);
  assert.deepEqual(hideCampaign(storage, hiddenCampaigns(storage), "two", false), []);
  assert.deepEqual(hiddenCampaigns(storage), []);
  assert.equal(data.get("existing"), "abc");
  assert.deepEqual(hideCampaign(null, [], "three"), ["three"]);
  assert.deepEqual(hiddenCampaigns({ getItem: () => "{invalid" }), []);
});
