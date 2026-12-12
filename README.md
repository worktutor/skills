# WorkTutor CLI

Create a short brief for AI work. Fill in the context, limits, and check, then
paste the brief into your AI chat.

Run from this directory with Node.js and npm installed.

```sh
node bin/worktutor.js goal "Prepare a launch brief"
```

Run `goal` without text to get a blank template. The CLI runs offline and has
no package dependencies.

`login` is a placeholder for `npx worktutor login`. It reports that sign-in is
unavailable and exits with status 1.

Run `npm pack --dry-run` to check which files npm will include in the package.
