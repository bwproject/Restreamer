/*
 * ProjectBW Enhanced RTMP for OBS Studio
 * Copyright (C) 2026 ProjectBW
 *
 * This program is free software; you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation; either version 2 of the License, or
 * (at your option) any later version.
 */

#include <obs-module.h>

#ifndef PLUGIN_VERSION
#define PLUGIN_VERSION "0.1.0"
#endif

OBS_DECLARE_MODULE()
OBS_MODULE_USE_DEFAULT_LOCALE("bw-enhanced-rtmp", "en-US")

bool obs_module_load(void)
{
    obs_log(LOG_INFO,
            "ProjectBW Enhanced RTMP plugin scaffold loaded (version %s). "
            "Multitrack custom-RTMP output is not implemented yet.",
            PLUGIN_VERSION);
    return true;
}

void obs_module_unload(void)
{
    obs_log(LOG_INFO, "ProjectBW Enhanced RTMP plugin unloaded");
}
