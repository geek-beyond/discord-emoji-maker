const app = process.env.DISCORD_APPLICATION_ID;
const token = process.env.DISCORD_BOT_TOKEN;
const guild = process.argv.find((arg) => arg.startsWith("--guild="))?.slice(8);
const global = process.argv.includes("--global");
if (
  !app ||
  !/^\d{16,22}$/.test(app) ||
  !token ||
  Boolean(guild) === global ||
  (guild && !/^\d{16,22}$/.test(guild))
) {
  console.error(
    "Set DISCORD_APPLICATION_ID / DISCORD_BOT_TOKEN in .dev.vars, then specify --guild=SERVER_ID or --global.",
  );
  process.exit(1);
}
const command = {
  name: "emoji",
  description: "テキストからサーバー絵文字を作成します",
  type: 1,
  default_member_permissions: "8796093022208",
};
if (global) Object.assign(command, { contexts: [0], integration_types: [0] });
const route = guild
  ? `applications/${app}/guilds/${guild}/commands`
  : `applications/${app}/commands`;
const response = await fetch(`https://discord.com/api/v10/${route}`, {
  method: "POST",
  headers: { Authorization: `Bot ${token}`, "Content-Type": "application/json" },
  body: JSON.stringify(command),
  signal: AbortSignal.timeout(15_000),
});
if (!response.ok) {
  console.error(`Discord command registration failed (HTTP ${response.status}).`);
  process.exit(1);
}
console.log(`/emoji registered (${guild ? "guild" : "global"}).`);
