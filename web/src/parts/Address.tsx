// An address or a folder that a narrow screen breaks after a dot, a colon or a slash, never
// inside a word (photos.<wbr>example.<wbr>com, /Volumes/<wbr>Hobbies/<wbr>books).
export function Address({ text }: { text: string }) {
  return <>{text.split(/(?<=[.:]|[^/]\/)/).map((t, i) => <>{i ? <wbr /> : null}{t}</>)}</>;
}
