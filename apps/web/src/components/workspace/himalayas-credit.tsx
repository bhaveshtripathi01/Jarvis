export function HimalayasCredit({ url }: { url: string }) {
  if (!url.startsWith("https://himalayas.app/")) return null;
  return <a className="section-link text-xs" href={url} target="_blank" rel="noopener noreferrer">Source: Himalayas</a>;
}
