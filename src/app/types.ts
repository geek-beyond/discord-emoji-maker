export interface Session {
  id: string;
  guildId: string;
  ownerId: string;
  revision: number;
  state: string;
  expires: number;
  text: string;
  name: string;
  color: string;
  outline: string;
}
export interface Effect {
  response: { type: number; data?: Record<string, unknown> };
  action?: "render" | "register" | "cancel";
  session?: Session;
  expectedRevision: number;
}
export interface Envelope {
  id: string;
  type: number;
  application_id: string;
  token: string;
  data?: { custom_id?: string };
}
export interface StoredSession {
  payload: string;
  png: string | null;
}
