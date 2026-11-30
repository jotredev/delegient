/** Where `releases/latest/download/<asset>` links point. */
export const RELEASE_DOWNLOAD_URL = `https://github.com/jotredev/delegient/releases/latest/download`;

/** The desktop release assets, by platform: `[label, asset file name]`. */
export const DESKTOP_DOWNLOADS: { platform: string; assets: [label: string, asset: string][] }[] = [
  { platform: "macOS Apple silicon", assets: [["Disk image", "Delegient-darwin-arm64.dmg"], ["Zip", "delegient-darwin-arm64.zip"]] },
  { platform: "macOS Intel", assets: [["Disk image", "Delegient-darwin-x64.dmg"], ["Zip", "delegient-darwin-x64.zip"]] },
  { platform: "Windows x64", assets: [["Installer", "delegient-win32-x64.exe"]] },
  {
    platform: "Linux x64",
    assets: [["AppImage", "delegient-linux-x64.AppImage"], ["Debian / Ubuntu", "delegient-linux-x64.deb"], ["Fedora / RHEL", "delegient-linux-x64.rpm"]],
  },
];

export function downloadUrl(asset: string): string {
  return `${RELEASE_DOWNLOAD_URL}/${asset}`;
}
