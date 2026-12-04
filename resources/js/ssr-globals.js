import "core-js/actual/url/index.js";
import { Blob, File } from "blob-polyfill";

// Inertia checks these host types even while rendering ordinary links/forms.
Object.assign(globalThis, { Blob, File });
