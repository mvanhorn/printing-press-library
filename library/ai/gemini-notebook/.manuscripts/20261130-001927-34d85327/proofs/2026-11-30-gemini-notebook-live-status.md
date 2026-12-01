# Live verification status

The public Discovery specification returned HTTP 200. The official ListNotebooks route returned the expected HTTP 401 without OAuth.

The user authorized the default quota project and API enablement if needed. The existing Cloud CLI and ADC sessions failed noninteractively with a Google reauthentication requirement. A separate local OAuth login is awaiting personal-account consent for Notebook read-only scope. The authorized project has no verified service-enable status in this run. No authenticated Notebook requests have run.

The working CLI passed local contract tests, all seven shipcheck legs, and final code review. Live acceptance and library promotion remain pending.
