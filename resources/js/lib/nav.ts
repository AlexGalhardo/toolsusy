/** Page is one entry of the sidebar's navigation. */
export type Page = {
  href: string;
  label: string;
  /** icon names an icon in components/Icon.tsx. */
  icon: string;
  document?: boolean;
  /** external marks a link to another site: it opens in a new tab. */
  external?: boolean;
};

/** The documentation site (the Astro site in site/), published at /docs. */
const documentationURL = "https://alexgalhardo.github.io/toolsusy/docs/";

/** The tools and the account: what somebody comes to the app to use. */
export const mainPages: Page[] = [
  { href: "/", label: "All tools", icon: "grid" },
  { href: "/tools/api-client", label: "API Client", icon: "send" },
  { href: "/account", label: "Settings", icon: "user" },
];

/** Sister apps in the ecosystem, separated by <hr/> in the sidebar. */
export const ecosystemPages: Page[] = [
  {
    href: "https://alexgalhardo.github.io/doclip/",
    label: "DoClip",
    icon: "external",
    document: true,
    external: true,
  },
  {
    href: "https://stuarty.com/",
    label: "Stuarty",
    icon: "external",
    document: true,
    external: true,
  },
];

/**
 * The links at the foot of the sidebar, ordered consistently with DoClip.
 */
export const footerPages: Page[] = [
  { href: "/account#history", label: "History", icon: "history" },
  { href: "/licenses", label: "Licenses", icon: "scale" },
  { href: "/report-bug", label: "Report Bug", icon: "bug" },
  { href: documentationURL, label: "Documentation", icon: "document", document: true, external: true },
];

/** Every page the sidebar links to. */
export const headerPages: Page[] = [...mainPages, ...footerPages, ...ecosystemPages];
