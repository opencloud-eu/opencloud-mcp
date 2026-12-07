// the page of every view: the component that vite.config.js resolves "view" to
import { createRoot } from "react-dom/client";
import View from "view";
import "./main.css";

createRoot(document.getElementById("app")).render(<View />);
