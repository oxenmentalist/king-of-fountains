#include <stdint.h>
void kof_run(const char *html, const char *controls);
void kof_show(uint64_t identifier, const char *path);
void kof_focus(uint64_t identifier);
void kof_begin(uint64_t identifier, uint64_t revision);
void kof_unchanged(uint64_t identifier, uint64_t revision);
void kof_update(uint64_t identifier, uint64_t revision, const char *payload);
void kof_status(uint64_t identifier, uint64_t revision, const char *message);
void kof_evaluate(uint64_t identifier, uint64_t token, const char *script);
void kof_action(uint64_t identifier, const char *action);
void kof_snapshot(uint64_t identifier, uint64_t token, const char *path);
void kof_export_pdf(uint64_t identifier, uint64_t token, const char *path);
void kof_inspect_pdf(uint64_t token, const char *path);
void kof_follow(uint64_t identifier, int line);
void kof_resize(uint64_t identifier, int width, int height);
void kof_stop(void);
