// xterm.js uses the browser font stack for every cell. The regular
// "JetBrains Mono" families do not contain the Nerd Font / Powerline glyphs
// used by starship, oh-my-zsh or powerlevel10k prompts, so list the Nerd Font
// variants first and keep the plain fonts as a fallback.
export const TERMINAL_FONT_FAMILY =
  "'JetBrainsMono Nerd Font', 'JetBrainsMono NF', 'JetBrainsMono Nerd Font Mono', 'JetBrainsMonoNL Nerd Font', 'JetBrains Mono', 'Fira Code', 'Hack', monospace";
