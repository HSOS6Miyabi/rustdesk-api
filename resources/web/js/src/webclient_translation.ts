import { LANGS } from "./gen_js_from_hbb";

// The WebClient ships an older generated language table than the pinned
// Flutter UI. Keep these missing labels independent of protocol generation.
const zhCn: Readonly<Record<string,string>> = {
  "Scale original": "原始尺寸",
  "Scale adaptive": "适应窗口",
  "Scale custom": "自定义缩放",
  "Decrease": "缩小",
  "Increase": "放大",
  "True color (4:4:4)": "真彩模式（4:4:4）",
  "Back": "回退",
  "Home": "主页",
  "Apps": "应用",
  "Image Quality": "画质",
  "Follow remote cursor": "跟随远程光标",
  "Follow remote window focus": "跟随远程窗口焦点",
  "Zoom cursor": "缩放光标",
  "Show quality monitor": "显示质量监测",
  "terminal-admin-login-tip": "请输入被控端的管理员账号和密码。",
};
const en: Readonly<Record<string,string>> = {
  "terminal-admin-login-tip": "Enter the username and password of an administrator on the remote device.",
};

const webLanguage = (() => {
  try {
    return new URLSearchParams(window.location.search).get("lang") || "";
  } catch {
    return "";
  }
})();
const dictionaries: Record<string, Record<string,string>> = LANGS;

export function translate(locale: string, text: string): string {
  const chosen = webLanguage || locale;
  const tag = chosen.toLowerCase().replace(/_/g, "-");
  const simplified = tag === "cn" || tag === "zh" || tag === "zh-cn" ||
    tag === "zh-sg" || tag === "zh-hans" || tag.startsWith("zh-hans-");
  const language = simplified ? "cn" : webLanguage || locale.slice(-2).toLowerCase();
  const key = text === "verify_rustdesk_password_tip" ? "Please enter your password" : text;
  const localized = dictionaries[language]?.[key] || (language === "cn" ? zhCn[key] : undefined);
  if (typeof localized === "string" && localized) return localized;
  const fallback = dictionaries.en[key] || en[key];
  return typeof fallback === "string" && fallback ? fallback : key;
}
