function metadata(name: string): string | undefined {
  return document.querySelector<HTMLMetaElement>(`meta[name="${name}"]`)?.content || undefined;
}

export const runtime = {
  name: "Woodquill",
  version: metadata("woodquill-version") ?? "0.0.0-dev",
  serverURL: metadata("woodquill-server-url"),
};
