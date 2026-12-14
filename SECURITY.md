# Security Policy

## Supported Versions

| Version | Supported          |
| ------- | ------------------ |
| 16.x    | :white_check_mark: |
| < 16    | :x:                |

## Reporting a Vulnerability

This project is a bootstrap script for setting up a development machine.
It does not process user data and does not run as a service.

**Please do not open a public issue for a security problem.** A public
issue is read by everybody, and the report of a vulnerability that is
public is a vulnerability that is not fixed yet.

Report it privately instead:

- by the private reporting of the repository on GitHub:
  <https://github.com/AlexanderNarbaev/opencode_initializer/security/advisories/new>
- or by the advisories of the repository on GitVerse:
  <https://gitverse.ru/AlexanderNarbaev/opencode_initializer>

What to write:

- what the problem is, and the steps that bring it about
- the version of the project (`bash setup.sh --version`) and of the machine
- what a person who does the same thing gets instead of the problem

What happens after the report:

1. The report is acknowledged within three days.
2. The problem is confirmed or declined within fourteen days.
3. A fix is prepared, and the version that carries it is released.
4. The report is published together with the fix, unless the reporter
   asks for the report to stay private.

### The keys are never to be written into the repository

The keys of the providers of the machine are given as the arguments of
the installer or through the environment, and they are never written
into the tree of the project:

```bash
bash setup.sh --full --deepseek-key "sk-..."
```

The file of the keys of the machine is closed to everybody but the
person of the machine:

```bash
chmod 600 ~/.config/opencode/secrets.env
```

### The installer writes to the machine

The installer writes to the home of the person and to the system of the
person, and it raises the rights of the person to do so. A program that
the installer runs with those rights is a program that the installer
must know: the programs that the installer fetches are checked against
the sums that the registry of the tools of the project holds, and the
files of the release carry the signature of the release.

If you find a way to make the installer run a program of your own
without the sums, that is a report of a vulnerability, and it is
reported the same way.

## The Advisories of the project

The list of the advisories of the project is published here:

- <https://github.com/AlexanderNarbaev/opencode_initializer/security/advisories>

## Russian

Политика безопасности проекта описана в файле
[SECURITY.md.ru.md](SECURITY.md.ru.md): как сообщить об уязвимости
приватно, что происходит после сообщения, и почему ключи не пишутся
в репозиторий.
