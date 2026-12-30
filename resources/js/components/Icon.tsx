import type { SVGProps } from "react";

/**
 * The icon set, authored rather than installed.
 *
 * There are few enough icons that a package would cost more than it saves, and
 * DESIGN.md asks for one consistent stroke: every path below is drawn on the
 * same 24px grid at 1.75 stroke with round caps and joins, so nothing is
 * heavier or lighter than its neighbour. No emoji and no icon font stand in
 * for one of these.
 */
const paths = {
  /** The project mark: a trace stepping up, like a signal on an instrument. */
  trace: "M3 17.5 8 17.5 8 11 13 11 13 6.5 21 6.5",
  search: "M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13ZM15.2 15.2 20 20",
  /** Pixel art to vector: a stepped edge becoming a curve. */
  vector: "M4 20V13h7V6h9M4 20h7M11 13h9",
  image: "M4 5h16v14H4zM4 15l4.5-4.5L13 15M14.5 12.5 20 18M15.5 9h.01",
  video: "M4 6h11v12H4zM15 10.5 20 7.5v9l-5-3z",
  audio: "M4 14V10h3l4-3.5v11L7 14H4zM15 9.5a4 4 0 0 1 0 5M18 7a7.5 7.5 0 0 1 0 10",
  document: "M6 3h7l5 5v13H6zM13 3v5h5",
  archive: "M4 7h16v13H4zM4 7l2-3h12l2 3M10 11h4",
  /** A sprite sheet: a frame grid. Three by two rather than a square, so it
   *  reads as a sheet of frames rather than as a layout or a table. */
  grid: "M3.5 5h17v14h-17zM9.17 5v14M14.83 5v14M3.5 12h17",
  download: "M12 4v11M7.5 10.5 12 15l4.5-4.5M5 19h14",
  upload: "M12 16V5M7.5 9.5 12 5l4.5 4.5M5 19h14",
  close: "M6 6l12 12M18 6 6 18",
  check: "M5 12.5 9.5 17 19 7",
  alert: "M12 4 2.5 20h19L12 4ZM12 10v4.5M12 17.5h.01",
  clock: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18ZM12 7.5V12l3.5 2",
  sun: "M12 16.5a4.5 4.5 0 1 0 0-9 4.5 4.5 0 0 0 0 9ZM12 2v2M12 20v2M4.2 4.2l1.4 1.4M18.4 18.4l1.4 1.4M2 12h2M20 12h2M4.2 19.8l1.4-1.4M18.4 5.6l1.4-1.4",
  moon: "M20 14.5A8.5 8.5 0 0 1 9.5 4a8.5 8.5 0 1 0 10.5 10.5Z",
  key: "M15.5 3a5.5 5.5 0 0 1 2.9 10.2L17 14.6l-1.5-1.5-2 2-2-2-7 7v-3l7-7A5.5 5.5 0 0 1 15.5 3Z",
  /** Compression: two edges pressed toward a line.
   *
   *  This replaces `scale`, which the three compression tools used and which
   *  was drawn as a waste bin — so every "compress" tool on the index showed
   *  a delete icon. One name was carrying two meanings and was drawn as
   *  neither; this is one of them and `sliders` is the other. */
  compress: "M12 3v6M9 6.5 12 9.5 15 6.5M12 21v-6M9 17.5 12 14.5 15 17.5M3.5 12h17",
  /** A panel of settings: two tracks with a handle on each. The other half
   *  of what `scale` was being asked to mean, on the option panels. */
  sliders: "M4 8h7M15 8h5M4 16h3M11 16h9M13 5.5v5M9 13.5v5",
  external: "M14 4h6v6M20 4l-8 8M18 14v6H4V6h6",
  /** The navigation menu, at the one weight the rest of the set uses: three
   *  rules on the 24px grid rather than the heavier three-bar glyph an icon
   *  font would supply. */
  menu: "M4 7h16M4 12h16M4 17h16",
  /** A person, for the signed-in account. Head and shoulders, which is the
   *  plain reading of "the account" and needs no avatar image to stand in
   *  for a name. */
  user: "M12 11.5a3.75 3.75 0 1 0 0-7.5 3.75 3.75 0 0 0 0 7.5ZM4.75 20a7.25 7.25 0 0 1 14.5 0",
  /** A disclosure chevron, pointing down: the menu opens below its trigger. */
  chevron: "M7.5 10.5 12 15l4.5-4.5",
  /** Leaving: a door with the way out drawn through it. Its own glyph rather
   *  than `external`, which is an arrow leaving the page and reads as "opens
   *  in a new tab" — the wrong promise on the control that ends a session. */
  signout: "M14 4h4a1 1 0 0 1 1 1v14a1 1 0 0 1-1 1h-4M10.5 15.5 14 12l-3.5-3.5M14 12H4",
  /** An eye, and an eye crossed out, for revealing a password field. */
  eye: "M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12ZM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6Z",
  eyeOff:
    "M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12ZM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM4 20 20 4",
  /** An open ring, paired with `check` in checklists such as PasswordStrength. */
  circle: "M12 20a8 8 0 1 0 0-16 8 8 0 0 0 0 16Z",
  /** Sending an outbound request in the API Client workbench. */
  send: "M21 3 10 14M21 3l-6.5 18-4.5-7L3 9.5 21 3Z",
  /** Copying text or a link to the clipboard. */
  copy: "M9 9h10v11H9zM5 15H4a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v1",
  /** Adding a new row, collection, or variable. */
  plus: "M12 5v14M5 12h14",
  /** Removing a saved item or clearing a list. */
  trash: "M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3",
  /** Navigating back to the previous page. */
  arrowLeft: "M19 12H5M12 19l-7-7 7-7",
  /** Printing an image or PDF directly. */
  printer: "M6 18H4a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2h-2M6 9V3h12v6M6 14h12v7H6z",
  /** Bug reporting & error logs. */
  bug: "M8 2l1.88 1.88M14.12 3.88 16 2M9 7.13V6a3 3 0 1 1 6 0v1.13M12 20c-3.3 0-6-2.7-6-6v-3a4 4 0 0 1 4-4h4a4 4 0 0 1 4 4v3c0 3.3-2.7 6-6 6ZM12 20v-9M6 13H2M22 13h-4",
  /** Open-source licences balance scale. */
  scale: "M12 3v18M7 21h10M3 7h2c2 0 5-1 7-2 2 1 5 2 7 2h2M2 16l3-8 3 8c-.87.65-1.92 1-3 1s-2.13-.35-3-1ZM16 16l3-8 3 8c-.87.65-1.92 1-3 1s-2.13-.35-3-1Z",
  /** Queue & conversion history. */
  history: "M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8M3 3v5h5M12 7v5l4 2",
  /** QR Code matrix icon. */
  qr: "M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h3v3h-3zM18 18h3v3h-3zM14 20h2M20 14h1",
  /** Local Wi-Fi signal icon. */
  wifi: "M12 20h.01M2 8.82a15 15 0 0 1 20 0M5 12.86a10 10 0 0 1 14 0M8.5 16.43a5 5 0 0 1 7 0",
  /** Network diagnostics globe icon. */
  network: "M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20ZM2 12h20M12 2a15 15 0 0 1 0 20M12 2a15 15 0 0 0 0 20",
  /** CPU / System hardware telemetry icon. */
  cpu: "M4 4h16v16H4zM9 9h6v6H9zM9 1v3M15 1v3M9 20v3M15 20v3M20 9h3M20 14h3M1 9h3M1 14h3",
} as const;

/** Name is an icon in the set. */
export type IconName = keyof typeof paths;

interface Props extends Omit<SVGProps<SVGSVGElement>, "children"> {
  name: IconName;
  /** Label makes the icon meaningful on its own, for an icon-only control.
   *  Leaving it out marks the icon decorative, which is right beside text. */
  label?: string;
}

/** Icon draws one icon from the set. */
export default function Icon({ name, label, className, ...rest }: Props): React.ReactElement {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.75}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className ?? "size-5"}
      role={label ? "img" : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
      {...rest}
    >
      <path d={paths[name]} />
    </svg>
  );
}

/** Names returns every icon in the set, for a test that asserts each one is
 *  drawn on the same grid. */
export function iconNames(): IconName[] {
  return Object.keys(paths) as IconName[];
}
