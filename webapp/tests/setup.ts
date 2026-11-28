import { GlobalRegistrator } from "@happy-dom/global-registrator";

// A real origin, so location.pathname is "/" and history.pushState works.
GlobalRegistrator.register({ url: "http://localhost/" });
