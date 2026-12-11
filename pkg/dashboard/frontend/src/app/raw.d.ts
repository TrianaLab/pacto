// The frame test reads its fixture through Vite's ?raw import.
declare module '*.html?raw' {
  const text: string;
  export default text;
}
