---
layout: home

hero:
  name: mailnook
  text: A local mail inbox for development and tests
  tagline: Point your app's SMTP settings at Mailnook and read every email in a live terminal view and a web inbox. Built with Laravel Go, shipped as one binary that updates itself.
  image:
    src: /hero.png
    alt: Mailnook
  actions:
    - theme: brand
      text: Get started
      link: /getting-started/installation
    - theme: alt
      text: Quick start
      link: /getting-started/quick-start
    - theme: alt
      text: Benchmarks
      link: /reference/performance

features:
  - title: One inbox per port
    details: mailnook --inboxes=3 listens on 2525, 2526 and 2527. Point each app or test suite at its own port with nothing but MAIL_PORT.
  - title: Everything in one place
    details: One web inbox and one terminal view, with a tab per inbox and a dashboard that counts mail across all of them.
  - title: A live terminal view
    details: Every SMTP session shows up as it happens. Read, filter, delete and open messages without leaving the terminal.
  - title: A file you commit
    details: mailnook.yaml names the inboxes, ports and logins, so the whole team runs the same setup. mailnook init writes one.
  - title: Safe by default
    details: Mailnook listens on 127.0.0.1, sends nothing anywhere, and renders email HTML in a sandboxed frame with remote images off.
  - title: Built for tests
    details: A JSON API lists, reads and clears mail, and its wait endpoint answers as soon as the message a test expects arrives.
---
