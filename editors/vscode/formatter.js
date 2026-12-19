'use strict';

const { isAbsolute } = require('node:path');
const { execFile } = require('node:child_process');

// The binary path must be explicitly supplied by the user. Never discover it
// from a workspace, environment search path or a language-server request.
function format(binary, source) {
  if (!isAbsolute(binary)) throw new Error('Provide an absolute path to the Relgate CLI.');
  return new Promise((resolve, reject) => {
    const child = execFile(binary, ['fmt', '-policy', '-'],
      { encoding: 'utf8', timeout: 5000, windowsHide: true, maxBuffer: 4 * 1024 * 1024 },
      (error, stdout) => {
        if (error || (!stdout && source.trim())) reject(new Error('Cannot format this policy. Check the CLI and syntax.'));
        else resolve(stdout);
      });
    child.stdin.on('error', () => reject(new Error('Cannot send policy to the Relgate CLI.')));
    child.stdin.end(source);
  });
}

module.exports = { format };
