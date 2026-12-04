import {Call} from "@wailsio/runtime";

const url = document.getElementById("url");
const token = document.getElementById("token");
const out = document.getElementById("out");

document.getElementById("run").addEventListener("click", async () => {
    out.className = "";
    out.textContent = "running…";
    const started = performance.now();
    try {
        const result = await Call.ByName("main.SpikeService.Run", url.value, token.value);
        out.textContent = `${result}\nround trip from the UI: ${Math.round(performance.now() - started)} ms`;
        token.value = "";
    } catch (err) {
        out.className = "error";
        out.textContent = String(err?.message ?? err);
    }
});
