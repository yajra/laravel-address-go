// One chain per form. A later change always supersedes an unfinished load.
function connect(root) {
    const fields = ["region_id", "province_id", "city_id", "barangay_id"]
        .map(name => root.querySelector(`select[name="${name}"]`));
    const routes = ["provinces", "cities", "barangays"];
    const status = root.querySelector('[role="status"]');
    const retry = root.querySelector("[data-retry]");
    let active;
    let failedAt;

    async function load(start) {
        active?.abort();
        active = new AbortController();
        const { signal } = active;
        root.setAttribute("aria-busy", "true");
        retry.hidden = true;
        for (const field of fields.slice(start + 1)) {
            field.disabled = true;
            field.replaceChildren();
        }
        let index = start;
        try {
            for (; index < routes.length; index++) {
                const parent = fields[index];
                const child = fields[index + 1];
                if (!parent.value) {
                    status.textContent = "No address options available.";
                    return;
                }
                status.textContent = `Loading ${routes[index]}…`;
                const url = `${root.dataset.prefix}/${routes[index]}/${encodeURIComponent(parent.value)}`;
                const response = await fetch(url, { signal, headers: { Accept: "application/json" } });
                if (!response.ok) throw new Error("Lookup failed");
                const rows = await response.json();
                if (signal.aborted) return;
                if (!rows.length) {
                    status.textContent = `No ${routes[index]} found.`;
                    return;
                }
                const key = child.name === "barangay_id" ? "code" : child.name;
                const options = rows.map(row => new Option(row.name, row[key]));
                child.replaceChildren(...options);
                if (options.some(option => option.value === child.dataset.selected)) {
                    child.value = child.dataset.selected;
                }
                child.disabled = false;
            }
            status.textContent = "";
        } catch {
            if (signal.aborted) return;
            status.textContent = `Unable to load ${routes[index]}.`;
            failedAt = index;
            retry.hidden = false;
        } finally {
            if (!signal.aborted) root.setAttribute("aria-busy", "false");
        }
    }

    fields.slice(0, -1).forEach((field, index) => {
        field.addEventListener("change", () => load(index));
    });
    retry.addEventListener("click", () => load(failedAt));
    fields[0].form?.addEventListener("submit", event => {
        if (root.getAttribute("aria-busy") === "true" || !retry.hidden) {
            event.preventDefault();
            if (!retry.hidden) retry.focus();
        }
    });
    load(0);
}

document.querySelectorAll("[data-address]").forEach(connect);
