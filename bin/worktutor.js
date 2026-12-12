#!/usr/bin/env node

const [command, ...words] = process.argv.slice(2);

switch (command) {
  case undefined:
  case '-h':
  case '--help':
    console.log(`Usage: worktutor <command>

  goal [text]  Print a brief to fill in for AI work.
  login       Sign-in is not available in this version.`);
    break;

  case 'goal':
    console.log(`Goal: ${words.join(' ').trim() || '[What result do you need?]'}
Context: [What must the AI know?]
Limits: [What can the AI use or change?]
Check: [How will you check the result?]`);
    break;

  case 'login':
    console.error('WorkTutor sign-in is not available in this version.');
    process.exitCode = 1;
    break;

  default:
    console.error(`Unknown command: ${command}. Run worktutor --help.`);
    process.exitCode = 1;
}
