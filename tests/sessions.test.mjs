import { test } from "node:test";
import assert from "node:assert/strict";
import { DatabaseSync } from "node:sqlite";
import { readFileSync } from "node:fs";
import { claimSession, finishSession, readSession, purgeSessions } from "../src/app/sessions.ts";

function database() {
  const sql = new DatabaseSync(":memory:");
  sql.exec(readFileSync(new URL("../migrations/0001_sessions.sql", import.meta.url), "utf8"));
  return {
    prepare(query) {
      return {
        bind(...values) {
          return {
            async first() {
              return sql.prepare(query).get(...values) ?? null;
            },
            async run() {
              return { meta: { changes: Number(sql.prepare(query).run(...values).changes) } };
            },
          };
        },
      };
    },
    close() {
      sql.close();
    },
  };
}
function session() {
  return {
    id: "123",
    revision: 0,
    state: "rendering",
    expires: Math.floor(Date.now() / 1000) + 1800,
    text: "了解",
    name: "roger",
    color: "#111111",
    outline: "#ffffff",
    ownerId: "user",
    guildId: "guild",
  };
}

test("claim a revision only once, including competing registration requests", async () => {
  const db = database();
  try {
    const s = session();
    assert.equal(await claimSession(db, s, -1), true);
    assert.equal(await claimSession(db, s, -1), false);
    s.state = "ready";
    assert.equal(await finishSession(db, s, "rendering", "png-data"), true);
    const register = { ...s, revision: 1, state: "registering" };
    const results = await Promise.all([
      claimSession(db, register, 0),
      claimSession(db, register, 0),
    ]);
    assert.deepEqual(results.sort(), [false, true]);
    assert.equal(JSON.parse((await readSession(db, s.id)).payload).state, "registering");
    assert.equal(await claimSession(db, { ...s, revision: 1, state: "rendering" }, 0), false);
    assert.equal(
      await finishSession(db, { ...s, revision: 0, state: "ready" }, "registering", "stale"),
      false,
    );
    register.state = "registered";
    assert.equal(await finishSession(db, register, "registering", null), true);
    assert.equal(
      await claimSession(db, { ...register, revision: 2, state: "registering" }, 1),
      false,
    );
  } finally {
    db.close();
  }
});
test("expired sessions cannot be changed and are purged", async () => {
  const db = database();
  try {
    const s = { ...session(), expires: Math.floor(Date.now() / 1000) - 1 };
    await claimSession(db, s, -1);
    s.state = "ready";
    await finishSession(db, s, "rendering", "png");
    assert.equal(await claimSession(db, { ...s, revision: 1, state: "registering" }, 0), false);
    await purgeSessions(db);
    assert.equal(await readSession(db, s.id), null);
  } finally {
    db.close();
  }
});
