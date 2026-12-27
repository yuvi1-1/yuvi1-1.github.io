# yuvi1-1.github.io

My portfolio, live at **[yuvi1-1.github.io](https://yuvi1-1.github.io/)**.

![The home page: a live Raft cluster drawn as a timeline](assets/og.png)

The timeline at the top is a real Raft cluster. Five servers from [raftkv](https://github.com/yuvi1-1/raftkv), my
key-value store in Go, are compiled to WebAssembly and run in the browser. You can crash any of them. Only the clock, the
network and the disks are simulated, and they all follow one seed.

| Path | What it is |
|---|---|
| `index.html`, `assets/site.css` | The page. No framework and no build step |
| `assets/trace.js` | Draws the cluster and handles the controls |
| `assets/audit.js`, `assets/audit.json` | A real [TestPilot](https://github.com/yuvi1-1/testpilot) audit you can click through |
| `demo/cluster` | The five-server cluster around raftkv, with its tests |
| `demo/wasm` | Makes the cluster available to the page |
| `raft/` | Built files. `opening.json` is a recording shown until WebAssembly has loaded |

## Run it

```bash
python3 -m http.server      # http://localhost:8000
```

To rebuild the cluster (needs Go 1.24 or newer):

```bash
./demo/build.sh
```

The build also runs the tests: 150 random schedules of crashes and restarts, checking that no confirmed write is ever lost.

## Credits

The typeface is [Anek](https://github.com/EkType/Anek) by Ek Type, under the SIL Open Font License (`assets/fonts/OFL.txt`).
`raft/wasm_exec.js` comes from the Go project. The previous version of this site is on the
[`v1`](https://github.com/yuvi1-1/yuvi1-1.github.io/tree/v1) branch.
