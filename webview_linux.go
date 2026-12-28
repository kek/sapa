//go:build linux && cgo

package main

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

// Load WebKitGTK 4.1 on demand so the terminal client still builds and
// runs on machines without GTK development packages.
typedef void *Obj;
static void (*gtk_main_quit)(void);
static void (*webkit_policy_decision_ignore)(Obj);
static Obj (*webkit_navigation_policy_decision_get_navigation_action)(Obj);
static int (*webkit_navigation_action_is_user_gesture)(Obj);
static Obj (*webkit_navigation_action_get_request)(Obj);
static const char *(*webkit_uri_request_get_uri)(Obj);
static int (*gtk_show_uri_on_window)(Obj,const char*,unsigned,Obj);
static int (*gdk_event_get_keyval)(Obj,unsigned*);
static void (*gtk_widget_destroy)(Obj);

static int key(Obj window,Obj event,Obj data){
    unsigned k=0;
    if(!gdk_event_get_keyval(event,&k) || (k!='q' && k!=0xff1b)) return 0; // q or Esc
    gtk_widget_destroy(window);
    return 1;
}

static void loaded(Obj view,int event,Obj data){
    if(event==3){ // WEBKIT_LOAD_FINISHED
        puts("ready");
        fflush(stdout);
    }
}

static int policy(Obj view,Obj decision,int type,Obj window){
    if(type!=0 && type!=1) return 0; // navigation and new windows
    Obj action=webkit_navigation_policy_decision_get_navigation_action(decision);
    const char *uri=webkit_uri_request_get_uri(webkit_navigation_action_get_request(action));
    if(type==0 && uri && !strcmp(uri,"about:blank")) return 0;
    if(uri && webkit_navigation_action_is_user_gesture(action) &&
       (!strncmp(uri,"https://",8)||!strncmp(uri,"http://",7)))
        gtk_show_uri_on_window(window,uri,0,NULL);
    webkit_policy_decision_ignore(decision);
    return 1;
}

#define LOAD(name) if(!(name=dlsym(lib,#name))) return "WebKitGTK missing " #name
#define API(ret,name,args) ret (*name)args; LOAD(name)
static const char *show_mail(const char *library,const char *html){
    Obj lib=dlopen(library,RTLD_NOW|RTLD_LOCAL);
    if(!lib) return "Cannot load WebKitGTK 4.1 (libwebkit2gtk-4.1.so.0)";
    API(int,gtk_init_check,(int*,char***));
    API(Obj,gtk_window_new,(int));
    API(void,gtk_window_set_title,(Obj,const char*));
    API(void,gtk_window_set_default_size,(Obj,int,int));
    API(void,gtk_container_add,(Obj,Obj));
    API(void,gtk_widget_show_all,(Obj));
    API(void,gtk_main,(void));
    API(unsigned long,g_signal_connect_data,(Obj,const char*,void(*)(void),Obj,Obj,int));
    API(Obj,webkit_web_context_new_ephemeral,(void));
    API(Obj,webkit_web_view_new_with_context,(Obj));
    API(Obj,webkit_web_view_get_settings,(Obj));
    API(void,webkit_settings_set_enable_javascript,(Obj,int));
    API(void,webkit_web_view_load_html,(Obj,const char*,const char*));
    LOAD(gtk_main_quit);
    LOAD(gtk_widget_destroy);
    LOAD(gdk_event_get_keyval);
    LOAD(gtk_show_uri_on_window);
    LOAD(webkit_policy_decision_ignore);
    LOAD(webkit_navigation_policy_decision_get_navigation_action);
    LOAD(webkit_navigation_action_is_user_gesture);
    LOAD(webkit_navigation_action_get_request);
    LOAD(webkit_uri_request_get_uri);
    if(!gtk_init_check(NULL,NULL)) return "HTML viewer needs a graphical display";
    Obj win=gtk_window_new(0);
    gtk_window_set_title(win,"sapa — HTML message");
    gtk_window_set_default_size(win,960,760);
    Obj view=webkit_web_view_new_with_context(webkit_web_context_new_ephemeral());
    webkit_settings_set_enable_javascript(webkit_web_view_get_settings(view),0);
    gtk_container_add(win,view);
    g_signal_connect_data(win,"destroy",gtk_main_quit,NULL,NULL,0);
    g_signal_connect_data(win,"key-press-event",(void(*)(void))key,NULL,NULL,0);
    g_signal_connect_data(view,"load-changed",(void(*)(void))loaded,NULL,NULL,0);
    g_signal_connect_data(view,"decide-policy",(void(*)(void))policy,win,NULL,0);
    gtk_widget_show_all(win);
    webkit_web_view_load_html(view,html,NULL);
    gtk_main();
    return NULL;
}
*/
import "C"

import (
	"errors"
	"io"
	"os"
	"runtime"
	"unsafe"
)

// Nix builds can supply store paths with -ldflags -X.
var (
	webkitLibrary = "libwebkit2gtk-4.1.so.0"
	// Holds glib-networking, without which https images fail to load.
	gioModules = ""
	// GSettings schema directories (XDG_DATA_DIRS entries), without which
	// WebKitGTK draws nothing.
	schemaDirs = ""
)

func runViewer() error {
	runtime.LockOSThread()
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	lib := C.CString(webkitLibrary)
	defer C.free(unsafe.Pointer(lib))
	page := C.CString(string(data))
	defer C.free(unsafe.Pointer(page))
	if problem := C.show_mail(lib, page); problem != nil {
		return errors.New(C.GoString(problem))
	}
	return nil
}
