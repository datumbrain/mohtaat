# Security policy

Mohtaat is a read-only audit tool, but it runs an admin helper and reads sensitive
parts of the system, so security reports matter.

## Reporting a vulnerability

Please report privately rather than in a public issue:

- Use GitHub's **Report a vulnerability** button on the repository's Security tab
  (private vulnerability reporting).

Include what you found, the Mohtaat version, your macOS version and the steps to
reproduce it. You will get a reply within a few days. Once a fix is released, you
are welcome to be credited.

## What counts

- The admin helper (`mohtaatd`) accepting requests from something other than
  the signed app, or doing more than its fixed list of read-only commands.
- Anything that makes Mohtaat change the system, or send data off the Mac.
- A way to make the update check fetch or run something it shouldn't.

## Not vulnerabilities

- A malicious program that Mohtaat does not flag. It is triage, not antivirus,
  and says so. A detection idea or false negative is welcome as a normal issue.
- Findings on a Mac you already control as an administrator.

## Supported versions

Only the latest release gets fixes.
