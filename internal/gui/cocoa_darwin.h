#ifndef HYPER_COCOA_H
#define HYPER_COCOA_H

// The Hyper Stack window on macOS (AppKit). Every setter may be called from any
// thread; the work is done on the main thread. User actions are reported through
// goAction (implemented in Go).

void hs_run(int showAtStart);          // builds the UI and blocks in the main run loop
// hs_set_page makes the window show a web page instead of native controls. Call it before hs_run.
void hs_set_page(const char *url);
// hs_set_panel gives the menu bar icon a panel showing a web page. Call it before hs_run.
void hs_set_panel(const char *url);
void hs_quit(void);                    // makes hs_run return
void hs_show(void);                    // bring the window to the front
void hs_set_icon(const void *png, int len);
void hs_update(const char *json);      // the whole state, see mac_darwin.go
void hs_set_selection(const char *json);
void hs_set_job(const char *title, const char *log);
void hs_set_text(int which, const char *text); // 0 health, 1 log file

int hs_alert(const char *title, const char *msg, int warn, const char *b1, const char *b2, const char *b3);
char *hs_open_file(const char *title);   // malloc'd path or NULL
char *hs_open_folder(const char *title); // malloc'd path or NULL
// hs_snapshot_dialog lists snapshots (items: a JSON array of strings). Returns
// 0 save a new one (*outLabel is its label), 1 restore or 2 delete *outIndex, -1 close.
int hs_snapshot_dialog(const char *title, const char *msg, const char *items, char **outLabel, int *outIndex);
// hs_php_dialog edits the PHP settings in vals (memory MB, upload MB, seconds,
// form fields). Returns 1 when the user pressed Save.
int hs_php_dialog(int *vals);
int hs_install_dialog(const char *dir, int dirEditable, int httpPort, int httpsPort, int mysqlPort,
                      char **outDir, int *outPorts);

#endif
