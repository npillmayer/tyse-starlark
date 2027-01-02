inputs = (blocks.one("label"), blocks.one("description"))
length_params = (params.length("gap", default=px(12)),)

# Decide afresh at the width of each measurement or composition request.
def plan(r):
    a = r.intrinsic(r.args.label)
    b = r.intrinsic(r.args.description)
    left = a.max_content
    gap = r.params.gap
    if px(0) < left and 3 * left <= r.width and gap < r.width:
        # hbox rounds the second origin outwards before placing the child.
        advance = compose.extent(left, gap, px(0))
        right = compose.remaining(r.width, advance, px(0))
        if right > px(0) and right >= b.min_content:
            bounds = compose.widths(compose.extent(advance, px(0), b.min_content),
                                    compose.extent(advance, px(0), b.max_content))
            return bounds, left, right
    bounds = compose.widths(max(a.min_content, b.min_content),
                            max(a.max_content, b.max_content))
    return bounds, r.width, None

def intrinsic(r):
    bounds, _, _ = plan(r)
    return bounds

def compose_box(r):
    _, left, right = plan(r)
    label = r.layout_at(r.args.label, left)
    if right == None:
        return compose.vbox(label, compose.vspace(r.params.gap),
                            r.layout_at(r.args.description, r.width))
    return compose.hbox(label, compose.hspace(r.params.gap),
                        r.layout_at(r.args.description, right))
