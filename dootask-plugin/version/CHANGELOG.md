### Adapted to the New DooTask App Window
- Opens in the new DooTask app window; theme and safe area follow DooTask in real time
- Identity is now verified with the DooTask app token, no longer trusting user info sent by the client
- Downloads and exports go through short-lived download links
- Overdue borrow reminders now use an automatically created "资产管理" bot to call DooTask, so they keep working after the operator's token expires
- Requires DooTask 1.11.0 or later