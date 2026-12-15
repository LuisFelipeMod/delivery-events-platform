const paths = {
  cup: "M4 9h13v5a6 6 0 0 1-6 6h-1a6 6 0 0 1-6-6z M17 10h2a3 3 0 0 1 0 6h-2 M7 6c1-1-1-2 0-3 M11 6c1-1-1-2 0-3 M15 6c1-1-1-2 0-3",
  plus: "M12 5v14M5 12h14",
  close: "m6 6 12 12M6 18 18 6",
  arrow: "M4 12h16m-6-6 6 6-6 6",
  external: "M7 17 18 6M7 6h11v11",
  check: "m5 12 5 5L20 7",
  route:
    "M6 9a3 3 0 1 0 0-6 3 3 0 0 0 0 6Zm12 12a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM9 6h9a3 3 0 1 1 0 6H6a3 3 0 1 0 0 6h9",
  refresh: "M21 11a9 9 0 1 0-2 7M21 4v7h-7",
  activity: "M2 12h5l4-9 4 18 3-9h4",
  truck:
    "M2 17V5h13v12H8m7-9h4l3 5v4h-2m-5 0h1M4 17H2m6 0a2 2 0 1 1-4 0 2 2 0 0 1 4 0Zm12 0a2 2 0 1 1-4 0 2 2 0 0 1 4 0Z",
  flask: "M9 3h6M10 3v7L4 19q-1 2 2 2h12q3 0 2-2l-6-9V3M8 14h8",
  swap: "M3 7h17l-4-4m5 14H4l4 4",
  alert: "M12 3 2 20h20L12 3ZM12 10v4m0 3v.2",
  chart: "M4 20V9m6 11V4m6 16v-7m6 7V8",
};
export function Icon({ name, size = 18 }: { name: keyof typeof paths; size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.8}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d={paths[name]} />
    </svg>
  );
}

export function EmptyRoute() {
  return (
    <svg
      className="empty-route"
      viewBox="0 0 240 95"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <ellipse cx="49" cy="78" rx="32" ry="5" fill="#e7d6c5" stroke="none" />
      <ellipse cx="199" cy="51" rx="14" ry="3" fill="#e7d6c5" stroke="none" />
      <path d="M78 76c76 0 48-40 26-25-20 14 12 40 48 25 23-10 12-25 41-25" strokeDasharray="4 6" />
      <path d="M29 29h40l-5 45q0 5-15 5t-15-5Z" fill="#fffdf8" />
      <path d="M26 30h46v-6l-4-2-2-6H32l-2 6-4 2Z" fill="#f3d6bd" />
      <path d="M31 22h36M30 42h38l-3 23H33Z" fill="currentColor" />
      <ellipse
        cx="49"
        cy="53"
        rx="5"
        ry="8"
        transform="rotate(32 49 53)"
        stroke="none"
        fill="#fffdf8"
      />
      <path d="M53 46c-6 3-1 10-8 14" strokeWidth="1.5" />
      <path d="M199 49s-15-14-15-25a15 15 0 0 1 30 0c0 11-15 25-15 25Z" fill="#f3d6bd" />
      <circle cx="199" cy="24" r="5" fill="white" />
      <path d="M146 22v10m-5-5h10M88 10v6m-3-3h6m128 52v8m-4-4h8" strokeWidth="1.5" />
    </svg>
  );
}
