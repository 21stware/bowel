// A system call that Android's seccomp filter forbids answers ENOSYS here
// instead of killing the app.
//
// Go asks the kernel for pidfd_open the first time a program starts or
// waits for a process (os.checkPidfd), and Android before 12 forbids it:
// seccomp sends SIGSYS. An executable's runtime handles that SIGSYS and
// carries on (golang/go#69065), but the app is a shared library, whose
// runtime leaves SIGSYS to the host, and debuggerd's handler kills the
// app: an Android 10 TV crashed at start. Here the call fails as an old
// kernel's would, ENOSYS, and Go falls back to waiting without pidfds.

#include <errno.h>
#include <signal.h>
#include <string.h>
#include <ucontext.h>

#ifndef SYS_SECCOMP
#define SYS_SECCOMP 1
#endif

static struct sigaction mygo_sigsys_old;

static void mygo_sigsys(int sig, siginfo_t *info, void *ctx) {
	if (info != NULL && info->si_code == SYS_SECCOMP) {
		ucontext_t *uc = ctx;
		// The kernel has skipped the call; its result is the return register.
#if defined(__aarch64__)
		uc->uc_mcontext.regs[0] = (unsigned long)-ENOSYS;
		return;
#elif defined(__arm__)
		uc->uc_mcontext.arm_r0 = (unsigned long)-ENOSYS;
		return;
#elif defined(__x86_64__)
		uc->uc_mcontext.gregs[REG_RAX] = -ENOSYS;
		return;
#elif defined(__i386__)
		uc->uc_mcontext.gregs[REG_EAX] = -ENOSYS;
		return;
#endif
	}
	// Anything else is what it was: the previous handler's (debuggerd's).
	if (mygo_sigsys_old.sa_flags & SA_SIGINFO) {
		if (mygo_sigsys_old.sa_sigaction != NULL) {
			mygo_sigsys_old.sa_sigaction(sig, info, ctx);
			return;
		}
	} else if (mygo_sigsys_old.sa_handler != SIG_DFL && mygo_sigsys_old.sa_handler != SIG_IGN) {
		mygo_sigsys_old.sa_handler(sig);
		return;
	}
	signal(SIGSYS, SIG_DFL);
	raise(SIGSYS);
}

__attribute__((constructor)) static void mygo_sigsys_init(void) {
	struct sigaction sa;
	memset(&sa, 0, sizeof sa);
	sa.sa_sigaction = mygo_sigsys;
	sa.sa_flags = SA_SIGINFO | SA_ONSTACK | SA_RESTART;
	sigemptyset(&sa.sa_mask);
	sigaction(SIGSYS, &sa, &mygo_sigsys_old);
}
