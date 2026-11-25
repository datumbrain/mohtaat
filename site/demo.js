// The hero: one dot at a time drifts out of the grid. "I know this one" puts it
// back, as marking a finding does in the app. Severities are the app's own
// (docs/checks.md). Without this script the first finding simply stays shown.
(() => {
  const findings = [
    { at: [4, 3], sev: "medium", title: "An unsigned program is on the network", why: "Nobody has signed it and it holds an open connection. Small tools are often like this. So is malware." },
    { at: [6, 6], sev: "high", title: "A well-known site is redirected", why: "The hosts file sends it to another address. Legitimate software rarely does this." },
    { at: [2, 5], sev: "medium", title: "A shell startup file runs a download", why: "Every new terminal fetches a script and runs it. Some installers add this. So does malware." },
    { at: [5, 1], sev: "low", title: "The firewall is off", why: "Worth knowing. Many Macs are set up this way." },
  ];
  const $ = (id) => document.getElementById(id);
  const odd = $("odd"), hole = $("hole"), button = $("know");
  const sevName = { high: "High", medium: "Medium", low: "Low" };
  let i = 0;

  const place = (x, y, r) => { odd.setAttribute("cx", x); odd.setAttribute("cy", y); odd.setAttribute("r", r); };
  const home = ([col, row]) => [15 + col * 30, 15 + row * 30];

  function show(f) {
    const [x, y] = home(f.at);
    odd.setAttribute("class", "odd still");
    place(x, y, 10.5);
    hole.setAttribute("cx", x);
    hole.setAttribute("cy", y);
    odd.getBoundingClientRect(); // settle at home before drifting
    odd.setAttribute("class", "odd " + f.sev);
    place(x + 4, y - 4, 13);
    $("title").textContent = f.title;
    $("sev").textContent = sevName[f.sev];
    $("sev").className = "sev " + f.sev;
    $("why").textContent = f.why;
    button.textContent = "I know this one";
  }

  function clean() {
    $("title").textContent = "Nothing left to review";
    $("sev").textContent = "";
    $("why").textContent = "That is not proof of a clean Mac, only that nothing here looks off.";
    button.textContent = "Show the examples again";
  }

  button.addEventListener("click", () => {
    if (i >= findings.length) { i = 0; show(findings[0]); return; }
    odd.setAttribute("class", "odd");
    place(...home(findings[i].at), 10.5);
    i += 1;
    if (i >= findings.length) return clean();
    const next = i;
    button.disabled = true;
    setTimeout(() => { button.disabled = false; show(findings[next]); }, 550);
  });
  button.hidden = false;
})();
