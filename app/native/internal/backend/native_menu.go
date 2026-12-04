package backend

func (n *NativeOwner) menu() KernelMenuDTO {
	item := func(id, shortcut string, enabled bool) KernelMenuItem {
		return KernelMenuItem{ID: id, Type: "normal", LabelKey: "menu." + id, Visible: true, Enabled: enabled, Accelerator: shortcut}
	}
	group := func(id string, items ...KernelMenuItem) KernelMenuItem {
		return KernelMenuItem{ID: id, Type: "submenu", LabelKey: "menu." + id, Visible: true, Enabled: true, Items: items}
	}
	ready := n.state.Selected != nil
	quit := item("quit", "Ctrl+Q", true)
	quit.Role = "quit"
	role := func(id, shortcut string) KernelMenuItem {
		value := item(id, shortcut, true)
		value.Role = id
		return value
	}
	return KernelMenuDTO{Items: []KernelMenuItem{
		group("file", item("new-repository", "Ctrl+N", true), item("add-local-repository", "Ctrl+O", true), item("clone-repository", "Ctrl+Shift+O", true), item("discover-repositories", "", ready), item("fetch-all", "", ready), item("save-shelf", "", ready), item("show-shelves", "", ready), item("preferences", "Ctrl+,", true), quit),
		group("edit", role("undo", "Ctrl+Z"), role("redo", "Ctrl+Y"), role("cut", "Ctrl+X"), role("copy", "Ctrl+C"), role("paste", "Ctrl+V"), role("selectAll", "Ctrl+A"), item("find-in-file", "Ctrl+F", ready), item("replace-in-file", "Ctrl+H", ready), item("go-to-line", "Ctrl+G", ready), item("save-file", "Ctrl+S", ready), item("close-file", "Ctrl+W", ready)),
		group("view", item("show-changes", "Ctrl+1", ready), item("show-history", "Ctrl+2", ready), item("show-repository-list", "Ctrl+T", true), item("show-branches-list", "Ctrl+B", ready), item("show-worktrees-list", "", ready), item("show-filter", "Ctrl+Shift+L", ready), item("go-to-commit-message", "Ctrl+Alt+G", ready), item("all-actions", "Ctrl+Shift+P", true)),
		group("repository", item("fetch", "Ctrl+Shift+F", ready), item("pull", "Ctrl+Alt+P", ready), item("push", "Ctrl+P", ready), item("refresh", "Ctrl+R", ready), item("open-working-directory", "Ctrl+Shift+E", ready), item("create-worktree", "", ready), item("stash-all-changes", "", ready), item("show-stashed-changes", "", ready), item("recover-commit", "", ready), item("show-repository-settings", "", ready)),
		group("branch", item("create-branch", "Ctrl+Shift+N", ready), item("merge-options", "Ctrl+Shift+M", ready), item("rebase-branch", "", ready), item("branch-upstream", "", ready), item("pull-options", "", ready), item("undo-commit", "", ready)),
	}}
}
