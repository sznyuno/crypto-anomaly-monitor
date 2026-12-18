const username = (import.meta.env.VITE_TELEGRAM_BOT_USERNAME || "").trim().replace(/^@/, "");

export const botUsername = /^[a-z0-9_]{5,32}$/i.test(username) ? username : "";
export const botStartUrl = botUsername ? `https://t.me/${botUsername}?start=subscribe` : "";
