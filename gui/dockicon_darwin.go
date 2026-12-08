//go:build !nogui && darwin

// PipeNode Studio — Guido Cauli <guido.cauli@gmail.com>
//
// macOS non usa le icone delle finestre: il Dock mostra l'icona dell'app
// bundle oppure, per il binario avviato da terminale o dal pacchetto
// portabile, un'icona generica. setDockIcon imposta l'icona dell'applicazione
// in esecuzione (NSApp.applicationIconImage) in entrambi i casi.
package gui

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>
#include <stdlib.h>

static void pnsSetDockIcon(void *data, int len) {
	@autoreleasepool {
		NSData *d = [NSData dataWithBytes:data length:(NSUInteger)len];
		free(data);
		// il blocco trattiene d; l'icona si imposta sul thread principale
		dispatch_async(dispatch_get_main_queue(), ^{
			@autoreleasepool {
				NSImage *img = [[NSImage alloc] initWithData:d];
				if (img != nil) {
					[NSApp setApplicationIconImage:img];
					[img release];
				}
			}
		});
	}
}
*/
import "C"

func windowClassHints() {}

func setDockIcon(png []byte) {
	if len(png) == 0 {
		return
	}
	C.pnsSetDockIcon(C.CBytes(png), C.int(len(png)))
}
