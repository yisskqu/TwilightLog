export const colors = {
  ink: "#1a1e20",
  inkBody: "#222222",
  paper: "#ffffff",
  surface: "#ffffff",
  surfaceSoft: "#f5f7fa",
  accent: "#5f7681",
  accentWash: "rgba(95, 118, 129, 0.045)",
  muted: "#5c6469",
  hairline: "rgba(26, 30, 32, 0.12)",
  lineStrong: "rgba(26, 30, 32, 0.36)",
  danger: "#a3261c",
  success: "#3f6b4f",
} as const;

export const spacing = {
  xs: "4px",
  sm: "8px",
  md: "16px",
  lg: "24px",
  xl: "32px",
} as const;

export const radius = {
  none: "0px",
} as const;

export const typography = {
  display:
    '"LXGW WenKai", "Iowan Old Style", "Palatino Linotype", Palatino, "Songti SC", "Noto Serif SC", "Source Han Serif SC", serif',
  sans: '"Inter", "LXGW WenKai", system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif',
  mono: '"IBM Plex Mono", "LXGW WenKai", ui-monospace, SFMono-Regular, Consolas, "Liberation Mono", "PingFang SC", "Microsoft YaHei", monospace',
} as const;
