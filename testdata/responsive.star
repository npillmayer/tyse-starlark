def use_row(r):
    return r.width >= mm(100) and r.width > r.params.gap

def intrinsic(r):
    first, second = r.items
    a, b = r.intrinsic(first), r.intrinsic(second)
    lo = max(a.min_content, b.min_content)
    hi = max(a.max_content, b.max_content)
    if use_row(r):
        return compose.widths(compose.extent(lo, r.params.gap, lo),
                              compose.extent(hi, r.params.gap, hi))
    return compose.widths(lo, hi)

def compose_box(r):
    first, second = r.items
    gap = r.params.gap
    if use_row(r):
        track = (r.width - gap) / 2
        return compose.hbox(r.layout_at(first, track), compose.hspace(gap),
                            r.layout_at(second, track))
    return compose.vbox(r.layout_at(first, r.width), compose.vspace(gap),
                        r.layout_at(second, r.width))
