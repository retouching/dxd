import { createContext } from "react";

/** The address of the home page, for a page that is not on the address of the site. The router knows it on the other pages. */
export const HomeAddress = createContext<string | null>(null);
