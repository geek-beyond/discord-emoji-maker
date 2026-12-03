import type { Session, StoredSession } from "./types";

export async function readSession(db: D1Database, id: string): Promise<StoredSession | null> {
  return db
    .prepare("SELECT payload, png FROM sessions WHERE id = ?")
    .bind(id)
    .first<StoredSession>();
}
// A revision can be consumed only once, including across different isolates.
export async function claimSession(
  db: D1Database,
  session: Session,
  expected: number,
): Promise<boolean> {
  const payload = JSON.stringify(session);
  const result =
    expected < 0
      ? await db
          .prepare(
            "INSERT OR IGNORE INTO sessions (id, revision, state, expires, payload) VALUES (?, ?, ?, ?, ?)",
          )
          .bind(session.id, session.revision, session.state, session.expires, payload)
          .run()
      : await db
          .prepare(
            "UPDATE sessions SET revision = ?, state = ?, payload = ? WHERE id = ? AND revision = ? AND state = 'ready' AND expires > ?",
          )
          .bind(
            session.revision,
            session.state,
            payload,
            session.id,
            expected,
            Math.floor(Date.now() / 1000),
          )
          .run();
  return result.meta.changes === 1;
}
export async function finishSession(
  db: D1Database,
  session: Session,
  previousState: string,
  png: string | null,
): Promise<boolean> {
  const result = await db
    .prepare(
      "UPDATE sessions SET state = ?, payload = ?, png = ? WHERE id = ? AND revision = ? AND state = ?",
    )
    .bind(session.state, JSON.stringify(session), png, session.id, session.revision, previousState)
    .run();
  return result.meta.changes === 1;
}
export async function purgeSessions(db: D1Database): Promise<void> {
  await db
    .prepare("DELETE FROM sessions WHERE expires <= ?")
    .bind(Math.floor(Date.now() / 1000))
    .run();
}
