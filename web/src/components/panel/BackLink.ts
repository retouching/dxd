import { createLink } from "@tanstack/react-router";
import { BackAnchor } from "@/components/panel/BackAnchor";

/** Goes up to the page that holds this one. It is at the left of the title. */
export const BackLink = createLink(BackAnchor);
