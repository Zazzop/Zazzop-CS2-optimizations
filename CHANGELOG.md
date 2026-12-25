# Changelog

## 1.0.0 (unreleased)

- Started from CS-FPS-OS v1.2.0: engine, backup and restore, audit, service, task, startup, network, GPU and app steps.
- Split into a small engine and one module per area; three profiles instead of the Default and Extended sets.
- FACEIT guard: every change is checked against rules in `modules\FACEIT\FACEIT.psd1` before it is made.
- FACEIT checks run before and after every run and are compared.
